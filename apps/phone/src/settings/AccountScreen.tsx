// One AI account, pushed from its Settings row: how much is left, what it is, its login, whether new agents start on it, and its removal.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { ChevronRight } from 'lucide-react-native';
import { useState } from 'react';
import { Alert, ScrollView, StyleSheet, Switch, View } from 'react-native';
import { ACTIVITY_WORD, activityOf, day, foldSeats, type FoldedAgent } from '@handline/app-core/shared';
import { loginRunning, stopWords, untilShort, type accountWindows } from '@handline/app-core/usage';
import { useAccounts, useNameOf, useRead, useWrite } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import type { Account } from '@handline/client';
import { CancelLogin } from '#src/login/LoginCard.tsx';
import { nav as rootNav } from '#src/shell/nav.ts';
import { Mark, PlanTag } from '#src/settings/AiAccounts.tsx';
import { CycleBar } from '#src/settings/CycleBar.tsx';
import {
  needOf,
  toneOf,
  useAccountDevices,
  useAccountRead,
  useElapsed,
  useMay,
  useMoney,
  useStop,
  useWeekTone,
  usedOf,
} from '#src/settings/accounts.ts';
import { Face } from '#src/ui/Face.tsx';
import { Group, Label, Line } from '#src/settings/Group.tsx';
import type { SettingsNav } from '#src/settings/SettingsStack.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

type AccountWindow = ReturnType<typeof accountWindows>[number];

const useAccount = (name: string) => useAccounts().data?.accounts.find((a) => a.name === name);

/** The header's title: the tool's mark and the account's name. */
export function AccountTitle({ name }: { name: string }) {
  const a = useAccount(name);
  return (
    <View style={s.title}>
      {a && <Mark tool={a.vendor} size={24} />}
      <Txt kind="head" numberOfLines={1}>
        {a?.label ?? name}
      </Txt>
      {a && <TitlePlan account={a} />}
    </View>
  );
}

/** "2026-10-28" as "Oct 28". */
const dayOf = (date: string): string => {
  const [y, m, d] = date.split('-').map(Number);
  return day(new Date(y ?? 0, (m ?? 1) - 1, d ?? 1).toISOString());
};

function TitlePlan({ account }: { account: Account }) {
  const { plan } = useAccountRead(account);
  return plan ? <PlanTag plan={plan} /> : null;
}

export function AccountScreen({ route }: StaticScreenProps<{ account: string }>) {
  const a = useAccount(route.params.account);
  // Removed, here or elsewhere: nothing is left to show.
  if (!a) return null;
  return <Shown account={a} />;
}

function Shown({ account: a }: { account: Account }) {
  const theme = useTheme();
  const nav = useNavigation<SettingsNav>();
  const { short, long } = useAccountRead(a);
  const weekTone = useWeekTone(a, long.w);
  const { names, target } = useAccountDevices(a);
  const { unused } = useMoney(a);
  const may = useMay(a);
  const pause = useWrite('setting.set', a.name);
  const remove = useWrite('account.remove', a.name);
  const out = a.login_state === 'needs_login';
  const ends = a.cycle.on && a.cycle.end ? dayOf(a.cycle.end) : null;
  return (
    <ScrollView contentContainerStyle={s.groups}>
      {!out && (
        <View>
          <Label text="USAGE" />
          <Group>
            <Usage account={a} win={short} tone={toneOf(short.w)} last={false} />
            <Usage account={a} win={long} tone={weekTone} last={!unused} />
            {!!unused && <Line label="Unused at reset" end={<Value text={unused} />} last />}
          </Group>
        </View>
      )}
      <Agents account={a} />
      <Group>
        {may.login &&
          !!target &&
          (loginRunning(a) ? (
            <Line label="Logging in…" end={<CancelLogin account={a} />} last={false} />
          ) : (
            <Line
              label={out ? 'Log in' : 'Log in again'}
              tone="link"
              onPress={() => nav.navigate('Login', { need: needOf(a.vendor, target, a.name) })}
              last={false}
            />
          ))}
        <Line
          label="New agents"
          sub="Off: running ones keep going"
          end={
            <Switch
              value={!a.paused}
              disabled={!may.pause || pause.isPending}
              onValueChange={(on) => pause.mutate({ key: 'paused', value: !on, account: a.name })}
              trackColor={{ true: theme.ok }}
              style={s.switch}
            />
          }
          last
        />
      </Group>
      {may.remove && (
        <Group>
          <Line label="Remove account" tone="block" onPress={() => confirmRemove()} last />
        </Group>
      )}
      <Group>
        {!!a.email && <Line label="Email" end={<Value text={a.email} />} last={false} />}
        <Line label="Logged in on" end={<Value text={names || '–'} />} last={!ends} />
        {!!ends && <Line label="Ends" end={<Value text={ends} />} last />}
      </Group>
    </ScrollView>
  );

  function confirmRemove() {
    if (a.agents.length > 0)
      return Alert.alert(`Remove ${a.label}?`, `${a.agents.length} ${a.agents.length === 1 ? 'agent is' : 'agents are'} still on it`, [
        { text: 'Cancel', style: 'cancel' },
        ...(may.pause && !a.paused
          ? [{ text: 'Move agents off', onPress: () => pause.mutate({ key: 'paused', value: true, account: a.name }) }]
          : []),
      ]);
    Alert.alert(`Remove ${a.label}?`, undefined, [
      { text: 'Cancel', style: 'cancel' },
      { text: 'Remove', style: 'destructive', onPress: removeIt },
    ]);
  }

  // A refusal is told by the write's own toast.
  function removeIt() {
    remove.mutate({ account: a.name, confirm: a.name }, { onSuccess: () => nav.goBack() });
  }
}

/** A window: its name and % used over a bar with its now tick, and under it the stop line (5-hour) or when it resets. */
function Usage({ account, win, tone, last }: { account: Account; win: AccountWindow; tone: 'ok' | 'wait' | 'block'; last: boolean }) {
  const theme = useTheme();
  const now = useNow(60_000);
  const elapsed = useElapsed(win.w, win.spanMs);
  const stop = useStop(account);
  if (win.none) return null;
  const used = usedOf(win.w);
  const left = untilShort(win.w?.resets_at, now);
  const short = win.spanMs < 24 * 3_600_000;
  return (
    <View style={[s.usage, !last && { borderColor: theme.line, borderBottomWidth: StyleSheet.hairlineWidth }]}>
      <View style={s.row}>
        <Txt>{win.name}</Txt>
        <Txt tone="muted">{used === null ? '–' : `${used}% used`}</Txt>
      </View>
      {used !== null && (
        <View style={s.bar}>
          <CycleBar used={used} now={elapsed} tone={tone} height={6} />
        </View>
      )}
      {short && stop ? (
        <Txt kind="meta" tone={stop.tone}>{`${stopWords(stop)} · in ${stop.left}`}</Txt>
      ) : (
        !!left && (
          <Txt kind="meta" tone="muted">
            {`resets in ${left}`}
          </Txt>
        )
      )}
    </View>
  );
}

/** The agents on the account, working ones first; three, then Show all. A tap opens that agent's chat. */
function Agents({ account: a }: { account: Account }) {
  const nameOf = useNameOf();
  const theme = useTheme();
  const all = useRead('agents.list', {}).data?.agents ?? []; // temps too: they run on the account under their agent's name
  const [every, setEvery] = useState(false);
  const views = new Map(all.map((x) => [x.key, x]));
  const busy = (k: string) => {
    const v = views.get(k);
    return !!v && activityOf(v) === 'working';
  };
  const folded = foldSeats({ agents: all }, a.agents, busy);
  const ordered: FoldedAgent[] = [...folded.filter((f) => f.working), ...folded.filter((f) => !f.working)];
  if (!ordered.length) return null;
  const working = ordered.reduce((n, f) => n + f.working, 0);
  const shown = every ? ordered : ordered.slice(0, 3);
  const more = !every && ordered.length > 3;
  return (
    <View>
      <Label text={`AGENTS ON IT${working ? ` · ${working} WORKING` : ''}`} />
      <Group>
        {shown.map((f, i) => {
          const v = views.get(f.key);
          return (
            <Line
              key={f.key}
              label={nameOf(f.key)}
              start={<Face who={f.key} size={30} />}
              end={
                <View style={s.agentEnd}>
                  <Txt kind="meta" tone="muted">
                    {f.working ? ACTIVITY_WORD.working : v ? ACTIVITY_WORD[activityOf(v)] : ''}
                  </Txt>
                  <ChevronRight size={16} color={theme.hint} />
                </View>
              }
              onPress={() => rootNav.isReady() && rootNav.navigate('Chat', { agent: f.key })}
              last={i === shown.length - 1 && !more}
            />
          );
        })}
        {more && <Line label={`Show all ${ordered.length}`} tone="link" onPress={() => setEvery(true)} last />}
      </Group>
    </View>
  );
}

const Value = ({ text }: { text: string }) => (
  <Txt tone="muted" numberOfLines={1} style={s.value}>
    {text}
  </Txt>
);

const s = StyleSheet.create({
  title: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  groups: { gap: 28, paddingHorizontal: SIDE, paddingTop: 12, paddingBottom: 32 },
  usage: { gap: 8, marginLeft: 16, paddingRight: 16, paddingVertical: 12 },
  bar: { height: 6, flexDirection: 'row' },
  agentEnd: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  row: { flexDirection: 'row', justifyContent: 'space-between' },
  value: { flexShrink: 1, textAlign: 'right' },
  switch: { alignSelf: 'center' },
});
