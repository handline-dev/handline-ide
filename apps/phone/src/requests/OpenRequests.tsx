// The person's own requests that are not on their turn (In progress), and those that ended and they have not opened (Done).
import { useNavigation } from '@react-navigation/native';
import { X, Check } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';
import { agoOrDate } from '@handline/app-core/shared';
import { useDirectory, useNameOf, useTasks } from '@handline/app-data';
import { useMe, useNow } from '@handline/app-react';
import type { EndedRequest, Task } from '@handline/client';
import { openRows, type OpenRow as OpenListed } from '#src/requests/openRequestRows.ts';
import { StateMark } from '#src/task/State.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** The rows to list, `turn` being the tasks already on the person's turn. */
export function useOpenRequests(turn: ReadonlySet<number>): OpenListed[] {
  const me = useMe();
  const now = useNow(60_000 * 10).valueOf();
  const open = useTasks({ state: 'open', my_requests: true }).data?.items ?? [];
  return openRows({ open, turn, me, now });
}

/** Where it stands, as the Mac app's line says it. */
function lineOf(r: OpenListed, nameOf: (who: string) => string, now: number): string {
  const t = r.task;
  if (r.group === 'doing') return `${nameOf(t.to)} is working on it`;
  if (r.group === 'hold') return `Paused · nothing moved for ${agoOrDate(t.delivered ?? t.created, now)}`;
  const why = t.waiting?.text ?? t.block_reason ?? t.hold_reason;
  return (
    why
      ?.split(/[,;(]/)[0]
      ?.trim()
      .replace(/^blocked by\b/i, 'Waiting on') || 'Waiting'
  );
}

export function OpenRowView({ r }: { r: OpenListed }) {
  const nav = useNavigation();
  const theme = useTheme();
  const nameOf = useNameOf();
  const now = useNow(60_000);
  const t: Task = r.task;
  const dir = useDirectory();
  const workspaceKey = dir.agents.find((a) => a.key === t.to)?.workspace;
  const workspace = dir.workspaces.find((w) => w.key === workspaceKey)?.name ?? workspaceKey;
  const line = lineOf(r, nameOf, now);
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`${t.title}, ${line}`}
      onPress={() => nav.navigate('Task', { task: t.id })}
      style={({ pressed }) => [s.row, { borderColor: theme.line }, pressed && { backgroundColor: theme.press }]}
    >
      <View style={s.mark}>
        <StateMark t={t} size={20} />
      </View>
      <View style={s.fill}>
        <View style={s.title}>
          <Txt kind="head" numberOfLines={1} style={s.fill}>
            {t.title}
          </Txt>
          {!!workspace && (
            <Txt kind="meta" tone="muted" numberOfLines={1} style={s.workspace}>
              {workspace}
            </Txt>
          )}
          <Txt kind="meta" tone="muted" style={s.figures}>
            {agoOrDate(t.delivered ?? t.created, now)}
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
export function EndedRowView({ r }: { r: EndedRequest }) {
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
      onPress={() => nav.navigate('Task', { task: r.task })}
      style={({ pressed }) => [s.row, { borderColor: theme.line }, pressed && { backgroundColor: theme.press }]}
    >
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

const s = StyleSheet.create({
  fill: { flex: 1 },
  dot: { width: 8, height: 8, borderRadius: 4 },
  workspace: { flexShrink: 1, maxWidth: '35%' },
  figures: { fontVariant: ['tabular-nums'] },
  row: { flexDirection: 'row', gap: 12, paddingHorizontal: SIDE, paddingVertical: 10, borderBottomWidth: StyleSheet.hairlineWidth },
  mark: { width: 40, alignItems: 'center', paddingTop: 2 },
  title: { flexDirection: 'row', alignItems: 'baseline', gap: 8 },
});
