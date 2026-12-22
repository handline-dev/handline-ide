// One AI account, pushed from its Settings row: how much is left, what it is, its login, whether new agents start on it, and its removal.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { Alert, ScrollView, StyleSheet, Switch, View } from 'react-native';
import { loginRunning, type accountWindows } from '@handline/app-core/usage';
import { useAccounts, useWrite } from '@handline/app-data';
import type { Account } from '@handline/client';
import { CancelLogin } from '#src/login/LoginCard.tsx';
import { Mark } from '#src/settings/AiAccounts.tsx';
import { leftOf, needOf, toneOf, useAccountDevices, useAccountRead, useMay } from '#src/settings/accounts.ts';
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
    </View>
  );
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
  const { plan, short, long } = useAccountRead(a);
  const { names, target } = useAccountDevices(a);
  const may = useMay(a);
  const pause = useWrite('setting.set', a.name);
  const remove = useWrite('account.remove', a.name);
  const out = a.login_state === 'needs_login';
  return (
    <ScrollView contentContainerStyle={s.groups}>
      {!out && (
        <View>
          <Label text="USAGE" />
          <Group>
            <Usage name="This session" w={short} last={false} />
            <Usage name="This week" w={long} last />
          </Group>
        </View>
      )}
      <Group>
        {!!a.email && <Line label="Email" end={<Value text={a.email} />} last={false} />}
        <Line label="Plan" end={<Value text={out ? 'Logged out' : capital(plan ?? '–')} />} last={false} />
        <Line label="Runs on" end={<Value text={names || '–'} />} last={false} />
        <Line label="Agents on it" end={<Value text={String(a.agents.length)} />} last />
      </Group>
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

/** A window: its name and % left over a bar, and when it resets under it. */
function Usage({ name, w: { w, none }, last }: { name: string; w: AccountWindow; last: boolean }) {
  const theme = useTheme();
  const left = none ? null : leftOf(w);
  const resets = w?.resets_at ? resetsAt(w.resets_at) : '';
  return (
    <View style={[s.usage, !last && { borderColor: theme.line, borderBottomWidth: StyleSheet.hairlineWidth }]}>
      <View style={s.row}>
        <Txt>{name}</Txt>
        <Txt tone="muted">{left === null ? '–' : `${left}% left`}</Txt>
      </View>
      <View style={[s.track, { backgroundColor: theme.line }]}>
        {left !== null && <View style={[s.fill, { width: `${left}%`, backgroundColor: theme[toneOf(w)] }]} />}
      </View>
      {resets !== '' && (
        <Txt kind="meta" tone="muted">
          {resets}
        </Txt>
      )}
    </View>
  );
}

const Value = ({ text }: { text: string }) => (
  <Txt tone="muted" numberOfLines={1} style={s.value}>
    {text}
  </Txt>
);

/** "Resets at 3:20 PM" today, "Resets Friday 9:00 AM" on another day. */
function resetsAt(at: string): string {
  const d = new Date(at);
  const time = d.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' });
  if (d.toDateString() === new Date().toDateString()) return `Resets at ${time}`;
  return `Resets ${d.toLocaleDateString('en-US', { weekday: 'long' })} ${time}`;
}

const capital = (t: string) => t.charAt(0).toUpperCase() + t.slice(1);

const s = StyleSheet.create({
  title: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  groups: { gap: 28, paddingHorizontal: SIDE, paddingTop: 12, paddingBottom: 32 },
  usage: { gap: 6, marginLeft: 16, paddingRight: 16, paddingVertical: 12 },
  row: { flexDirection: 'row', justifyContent: 'space-between' },
  track: { height: 6, borderRadius: 3, overflow: 'hidden' },
  fill: { height: 6, borderRadius: 3 },
  value: { flexShrink: 1, textAlign: 'right' },
  switch: { alignSelf: 'center' },
});
