// Settings > AI ACCOUNTS: each account with its plan, its 5-hour and week bars, its Log in when logged out, and Add account.
import { useNavigation } from '@react-navigation/native';
import { ChevronRight } from 'lucide-react-native';
import { useState } from 'react';
import { Modal, Pressable, StyleSheet, View } from 'react-native';
import { loginRunning, stopWords } from '@handline/app-core/usage';
import { useAccounts, useAccountWindows, useRead } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { Account } from '@handline/client';
import { CancelLogin } from '#src/login/LoginCard.tsx';
import { needOf, TOOL_TITLE, useAccountDevices, useMay, useMoney, useStop, useWeekTone } from '#src/settings/accounts.ts';
import { CycleRow } from '#src/settings/CycleRow.tsx';
import { Group, Label, Line } from '#src/settings/Group.tsx';
import type { SettingsNav as Nav } from '#src/settings/SettingsStack.tsx';
import { TextButton } from '#src/ui/Button.tsx';
import { SkeletonLine, SkeletonMark } from '#src/ui/Skeleton.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { ToolMark } from '#src/ui/ToolMark.tsx';
import { Txt } from '#src/ui/Txt.tsx';

export function AiAccounts() {
  const me = useMe();
  const read = useAccounts();
  const accounts = read.data?.accounts.filter((a) => !a.person || a.person.key === me);
  const [adding, setAdding] = useState(false);
  if (!accounts)
    return (
      <View>
        <Label text="AI ACCOUNTS" />
        <AccountsShape />
      </View>
    );
  return (
    <View>
      <Label text="AI ACCOUNTS" />
      <Group>
        {accounts.map((a) => (
          <AccountLine key={a.name} account={a} />
        ))}
        <Line label="Add account" tone="link" onPress={() => setAdding(true)} last />
      </Group>
      <AddSheet open={adding} close={() => setAdding(false)} />
    </View>
  );
}

/** Two accounts while they load: the tool's tile, the name and the two bars of its windows. */
function AccountsShape() {
  const theme = useTheme();
  return (
    <View accessibilityLabel="Loading">
      <Group>
        {([44, 32] as const).map((name) => (
          <View key={name} style={[s.line, { borderColor: theme.line }]}>
            <SkeletonMark size={TILE} radius={s.tile.borderRadius} />
            <View style={s.words}>
              <SkeletonLine width={`${name}%`} />
              <SkeletonLine width="100%" kind="sub" />
              <SkeletonLine width="100%" kind="sub" />
            </View>
          </View>
        ))}
      </Group>
    </View>
  );
}

function AccountLine({ account: a }: { account: Account }) {
  const nav = useNavigation<Nav>();
  const theme = useTheme();
  const { target } = useAccountDevices(a);
  const { plan, short, long } = useAccountWindows(a);
  const weekTone = useWeekTone(a, long.w);
  const { credit } = useMoney(a);
  const stop = useStop(a);
  const may = useMay(a);
  const out = a.login_state === 'needs_login';
  const running = loginRunning(a);
  const end = running ? (
    may.login && <CancelLogin account={a} />
  ) : out ? (
    may.login && target && <TextButton label="Log in" onPress={() => nav.navigate('Login', { need: needOf(a.vendor, target, a.name) })} />
  ) : (
    <ChevronRight size={16} color={theme.hint} />
  );
  return (
    <Pressable
      accessibilityRole="button"
      onPress={() => nav.navigate('Account', { account: a.name })}
      style={({ pressed }) => [s.line, { borderColor: theme.line }, pressed && s.pressed]}
    >
      <Mark tool={a.vendor} />
      <View style={s.words}>
        <View style={s.head}>
          <Txt numberOfLines={1} style={s.shrink}>
            {a.label}
          </Txt>
          {!!plan && !out && <PlanTag plan={plan} />}
          {!!credit && !out && (
            <Txt kind="meta" tone="wait">
              {credit}
            </Txt>
          )}
        </View>
        {out || running ? (
          <Txt kind="meta" tone={out && !running ? 'wait' : 'muted'}>
            {running ? 'Logging in…' : 'Logged out'}
          </Txt>
        ) : (
          <>
            <CycleRow win={short} age={a.age_s} />
            <CycleRow win={long} age={a.age_s} tone={weekTone} />
            {!!stop && (
              <Txt kind="meta" tone={stop.tone} numberOfLines={1}>
                {stopWords(stop)}
              </Txt>
            )}
          </>
        )}
      </View>
      {end}
    </Pressable>
  );
}

/** The plan as a small outlined tag: Pro, Max. */
export function PlanTag({ plan }: { plan: string }) {
  const theme = useTheme();
  return (
    <View style={[s.tag, { borderColor: theme.lineStrong }]}>
      <Txt kind="meta" tone="muted" style={s.tagText}>
        {plan.charAt(0).toUpperCase() + plan.slice(1)}
      </Txt>
    </View>
  );
}

const TILE = 30;
/** A tool's mark on a rounded tile, as the drawn rows have it. */
export function Mark({ tool, size = TILE }: { tool: string; size?: number }) {
  const theme = useTheme();
  return (
    <View style={[s.tile, { width: size, height: size, backgroundColor: theme.raised, borderColor: theme.line }]}>
      <ToolMark tool={tool} size={size * 0.6} />
    </View>
  );
}

/** Which tool a new account is for; then the login sheet adds it on the daemon's own device. */
function AddSheet({ open, close }: { open: boolean; close: () => void }) {
  const nav = useNavigation<Nav>();
  const theme = useTheme();
  const self = useRead('node.status', {}).data?.nodes.find((n) => n.self);
  const pick = (vendor: string) => {
    close();
    nav.navigate('Login', { need: needOf(vendor, self) });
  };
  const ground = theme.dark ? theme.raised : theme.bg;
  return (
    <Modal visible={open} transparent animationType="slide" onRequestClose={close}>
      <Pressable style={s.dim} accessibilityLabel="Close" onPress={close} />
      <View style={s.sheet}>
        <View style={[s.choices, { backgroundColor: ground }]}>
          <Txt kind="meta" tone="muted" style={s.title}>
            {`Add an account on ${self?.name ?? 'this device'}`}
          </Txt>
          {(['claude', 'codex'] as const).map((v) => (
            <Pressable
              key={v}
              accessibilityRole="button"
              onPress={() => pick(v)}
              style={({ pressed }) => [s.choice, { borderColor: theme.line }, pressed && s.pressed]}
            >
              <Mark tool={v} size={26} />
              <Txt tone="link" style={s.big}>
                {TOOL_TITLE[v]}
              </Txt>
            </Pressable>
          ))}
        </View>
        <Pressable
          accessibilityRole="button"
          onPress={close}
          style={({ pressed }) => [s.cancel, { backgroundColor: ground }, pressed && s.pressed]}
        >
          <Txt tone="link" bold style={s.big}>
            Cancel
          </Txt>
        </Pressable>
      </View>
    </Modal>
  );
}

const s = StyleSheet.create({
  line: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    marginLeft: 16,
    paddingRight: 16,
    paddingVertical: 10,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  words: { flex: 1, gap: 4 },
  head: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  shrink: { flexShrink: 1 },
  tag: { borderWidth: StyleSheet.hairlineWidth, borderRadius: 4, paddingHorizontal: 4 },
  tagText: { lineHeight: 16 },
  tile: { borderRadius: 8, borderWidth: StyleSheet.hairlineWidth, alignItems: 'center', justifyContent: 'center' },
  dim: { flex: 1, backgroundColor: '#0006' },
  sheet: { position: 'absolute', left: 8, right: 8, bottom: 34, gap: 8 },
  choices: { borderRadius: 14, overflow: 'hidden' },
  title: { textAlign: 'center', paddingVertical: 14 },
  choice: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 10,
    height: 57,
    borderTopWidth: StyleSheet.hairlineWidth,
  },
  big: { fontSize: 20 },
  cancel: { height: 57, borderRadius: 14, alignItems: 'center', justifyContent: 'center' },
  pressed: { opacity: 0.5 },
});
