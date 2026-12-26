// The person's own requests that are not on their turn (In progress), and those that ended and they have not opened (Done).
import { useNavigation } from '@react-navigation/native';
import { Circle, CircleCheck, X, Check } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';
import { agoOrDate, span } from '@handline/app-core/shared';
import { useNameOf, useTasks } from '@handline/app-data';
import { useMe, useNow } from '@handline/app-react';
import type { EndedRequest, Task } from '@handline/client';
import { openRows, type OpenRow as OpenListed } from '#src/requests/openRequestRows.ts';
import { StateMark } from '#src/task/State.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** The rows to list, `turn` being the tasks already on the person's turn. */
export function useOpenRequests(turn: ReadonlySet<number>): OpenListed[] {
  const me = useMe();
  const open = useTasks({ state: 'open', my_requests: true }).data?.items ?? [];
  return openRows({ open, turn, me });
}

function lineOf(r: OpenListed, nameOf: (who: string) => string, now: number): string {
  const t = r.task;
  if (r.group === 'doing') return `${nameOf(t.to)} is working on it`;
  const quiet = span(now - Date.parse(t.last_activity ?? t.delivered ?? t.created));
  if (r.group === 'hold') return `Paused · nothing moved for ${quiet}`;
  const on = t.waiting?.tasks ?? [];
  if (on.length) return `Waits on ${on.map((n) => `T${n}`).join(', ')}`;
  const text = t.waiting?.text ?? t.block_reason;
  return text ? (text.split(/[,;(]/)[0] ?? text).trim() : 'Up next';
}

/** `check`: the box that picks the row, there only while rows are being picked; a press then picks it instead of opening it. */
export type Check = { on: boolean; toggle: () => void };

export function OpenRowView({ r, check }: { r: OpenListed; check?: Check }) {
  const nav = useNavigation();
  const theme = useTheme();
  const nameOf = useNameOf();
  const now = useNow(60_000);
  const t: Task = r.task;
  const line = lineOf(r, nameOf, now);
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`${t.title}, ${line}`}
      onPress={check ? check.toggle : () => nav.navigate('Task', { task: t.id })}
      style={({ pressed }) => [s.row, { borderColor: theme.line }, pressed && { backgroundColor: theme.press }]}
    >
      {check && <Box check={check} />}
      <View style={s.mark}>
        <StateMark t={t} size={20} />
      </View>
      <View style={s.fill}>
        <View style={s.title}>
          <Txt kind="head" numberOfLines={1} style={s.fill}>
            {t.title}
          </Txt>
          <Txt kind="meta" tone="muted" style={s.figures}>
            {agoOrDate(t.last_activity ?? t.created, now)}
          </Txt>
        </View>
        <Txt kind="sub" tone="muted" numberOfLines={1}>
          {line}
        </Txt>
      </View>
    </Pressable>
  );
}

/** A finished request the person has not opened: its mark, title, who ended it, the line it ended with, and the dot. */
export function EndedRowView({ r, check }: { r: EndedRequest; check?: Check }) {
  const nav = useNavigation();
  const theme = useTheme();
  const nameOf = useNameOf();
  const now = useNow(60_000);
  const word = r.state === 'done' ? 'Done' : 'Discarded';
  const line = r.line ? `${word} · ${r.line.replace(/\b[0-9a-f]{40}\b/g, (sha) => sha.slice(0, 8))}` : word;
  const Mark = r.state === 'done' ? Check : X;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`${r.title}, ${line}`}
      onPress={check ? check.toggle : () => nav.navigate('Task', { task: r.task })}
      style={({ pressed }) => [s.row, { borderColor: theme.line }, pressed && { backgroundColor: theme.press }]}
    >
      {check && <Box check={check} />}
      <View style={s.mark}>
        <Mark size={20} color={r.state === 'done' ? theme.ok : theme.muted} />
      </View>
      <View style={s.fill}>
        <View style={s.title}>
          <Txt kind="head" numberOfLines={1} style={s.fill}>
            {r.title}
          </Txt>
          {r.unseen && <View accessibilityLabel="New" style={[s.dot, { backgroundColor: theme.accent }]} />}
          <Txt kind="meta" tone="muted" style={s.figures}>
            {agoOrDate(r.at, now)}
          </Txt>
        </View>
        <Txt kind="sub" tone="muted" numberOfLines={1}>
          {`${nameOf(r.by)} · ${line}`}
        </Txt>
      </View>
    </Pressable>
  );
}

/** The empty place of a box, on a row with none, so every row of a section starts at the same x. */
export function BoxSlot() {
  return <View style={{ width: 22 }} />;
}

export function Box({ check }: { check: Check }) {
  const theme = useTheme();
  return check.on ? <CircleCheck size={22} color={theme.accent} /> : <Circle size={22} color={theme.muted} />;
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  dot: { width: 8, height: 8, borderRadius: 4 },
  figures: { fontVariant: ['tabular-nums'] },
  row: { flexDirection: 'row', gap: 12, paddingHorizontal: SIDE, paddingVertical: 10, borderBottomWidth: StyleSheet.hairlineWidth },
  mark: { width: 40, alignItems: 'center', paddingTop: 2 },
  title: { flexDirection: 'row', alignItems: 'baseline', gap: 8 },
});
