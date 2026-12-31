// The person's own requests that are not on their turn (In progress), and those that ended and they have not opened (Done).
import { useNavigation } from '@react-navigation/native';
import { X, Check } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';
import { agoOrDate, nameOf, plainRefs } from '@handline/app-core/shared';
import { progressLine, progressMark, useDirectory } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import type { EndedRequest, InProgressRequest } from '@handline/client';
import { MarkOf } from '#src/task/State.tsx';
import { NameTxt } from '#src/ui/NameTxt.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** A request whose work goes on: how all of it stands, in one line. */
export function OpenRowView({ r }: { r: InProgressRequest }) {
  const nav = useNavigation();
  const theme = useTheme();
  const dir = useDirectory();
  const now = useNow(60_000);
  const workspace = dir.workspaces.find((w) => w.key === r.workspace)?.name ?? r.workspace;
  const { text, stop } = progressLine(r, (agent) => nameOf(dir, agent));
  const bare = progressLine(r, () => '');
  const unnamed = bare.text === text && bare.stop?.text === stop?.text;
  const line = [text, stop?.text].filter(Boolean).join(' · ');
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`${r.title}, ${line}`}
      onPress={() => nav.navigate('Task', { task: r.task })}
      style={({ pressed }) => [s.row, { borderColor: theme.line }, pressed && { backgroundColor: theme.press }]}
    >
      <View style={s.mark}>
        <MarkOf state={progressMark(r) ?? 'waiting'} size={20} />
      </View>
      <View style={s.fill}>
        <View style={s.title}>
          <Txt kind="head" numberOfLines={1} style={s.fill}>
            {r.title}
          </Txt>
          {!!workspace && (
            <NameTxt width={48} kind="meta" tone="muted" numberOfLines={1} style={s.workspace}>
              {workspace}
            </NameTxt>
          )}
          {!!r.since && (
            <Txt kind="meta" tone="muted" style={s.figures}>
              {agoOrDate(r.since, now)}
            </Txt>
          )}
        </View>
        <NameTxt known={unnamed} width="64%" kind="sub" tone="muted" numberOfLines={2}>
          {!!text && stop ? `${text} · ` : text}
          {stop && (
            <Txt kind="sub" style={{ color: stop.red ? theme.block : theme.muted }}>
              {stop.text}
            </Txt>
          )}
        </NameTxt>
      </View>
    </Pressable>
  );
}

/** A finished request the person has not opened: its mark, title, who ended it, the line it ended with, and the dot. */
export function EndedRowView({ r }: { r: EndedRequest }) {
  const nav = useNavigation();
  const theme = useTheme();
  const dir = useDirectory();
  const now = useNow(60_000);
  const word = r.state === 'done' ? 'Done' : 'Discarded';
  const line = r.line ? `${word} · ${plainRefs(dir, r.line).replace(/\b[0-9a-f]{40}\b/g, (sha) => sha.slice(0, 8))}` : word;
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
        <NameTxt width="64%" kind="sub" tone="muted" numberOfLines={1}>
          {`${nameOf(dir, r.by)} · ${line}`}
        </NameTxt>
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
