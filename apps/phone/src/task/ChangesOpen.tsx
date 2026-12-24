// The change of a task under its ask: one row with the totals; a tap opens the whole change on its own page.
import { useNavigation } from '@react-navigation/native';
import { ChevronRight } from 'lucide-react-native';
import { useMemo } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { countedFiles } from '@handline/app-core/tasks';
import { useRead } from '@handline/app-data';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export type ChangeItem = { part: 'caption'; task: number; files: number; added: number; deleted: number };

/** The caption, then every file with its hunks, in the order of the change; nothing while the task has none. */
export function useChangeItems(task: number | null): ChangeItem[] {
  const names = useRead('task.changes', { task: task ?? 0 }, { enabled: task !== null }).data?.files;
  // The first read has each file's counts; a file's lines come when it is asked for by name.
  const asked = names?.map(({ repo, path }) => ({ repo, path })) ?? [];
  const d = useRead('task.changes', { task: task ?? 0, files: asked }, { enabled: task !== null && asked.length > 0 }).data;
  return useMemo(() => (task === null || !d ? NONE : itemsOf(task, d)), [task, d]);
}

const NONE: ChangeItem[] = [];

function itemsOf(task: number, d: NonNullable<Parameters<typeof countedFiles>[0]>): ChangeItem[] {
  const { files, counts } = countedFiles(d);
  if (files.length === 0) return NONE;
  const sums = files.map((f) => counts.get(f.path) ?? { added: 0, deleted: 0 });
  return [
    {
      part: 'caption',
      task,
      files: files.length,
      added: sums.reduce((n, c) => n + c.added, 0),
      deleted: sums.reduce((n, c) => n + c.deleted, 0),
    },
  ];
}

export const changeKey = () => 'changes';

export function Caption({ i }: { i: ChangeItem }) {
  const theme = useTheme();
  const nav = useNavigation();
  return (
    <Pressable
      accessibilityRole="button"
      onPress={() => nav.navigate('Changes', { task: i.task })}
      style={[s.caption, { borderColor: theme.line }]}
    >
      <Txt kind="meta" tone="muted" bold>{`${i.files} ${i.files === 1 ? 'FILE' : 'FILES'}`}</Txt>
      <Txt kind="sub" tone="ok" bold>{`+${i.added}`}</Txt>
      <Txt kind="sub" tone="block" bold>{`−${i.deleted}`}</Txt>
      <View style={s.fill} />
      <ChevronRight size={16} color={theme.muted} />
    </Pressable>
  );
}

export function ChangeRow({ i }: { i: ChangeItem }) {
  return <Caption i={i} />;
}

const s = StyleSheet.create({
  caption: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    paddingHorizontal: SIDE,
    paddingVertical: 12,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  fill: { flex: 1 },
});
