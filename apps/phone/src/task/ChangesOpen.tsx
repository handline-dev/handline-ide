// The whole change of a task laid open under its ask: a caption with the totals, then each file's diff one after another.
// The rows join the task's list, so scrolling is all it takes; each file's header sticks while its lines pass.
import { FileText } from 'lucide-react-native';
import { useMemo } from 'react';
import { StyleSheet, View } from 'react-native';
import { countedFiles, type DiffRow } from '@handline/app-core/tasks';
import { useRead } from '@handline/app-data';
import { Line } from '#src/task/FileScreen.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export type ChangeItem =
  | { part: 'caption'; files: number; added: number; deleted: number }
  | { part: 'file'; at: number; total: number; path: string; added: number; deleted: number }
  | { part: 'line'; at: number; row: DiffRow; n: number };

/** The caption, then every file's head and lines, in the order of the change; nothing while the task has none. */
export function useChangeItems(task: number | null): ChangeItem[] {
  const names = useRead('task.changes', { task: task ?? 0 }, { enabled: task !== null }).data?.files;
  // The first read has each file's counts; a file's lines come when it is asked for by name.
  const asked = names?.map(({ repo, path }) => ({ repo, path })) ?? [];
  const d = useRead('task.changes', { task: task ?? 0, files: asked }, { enabled: task !== null && asked.length > 0 }).data;
  return useMemo(() => (task === null || !d ? NONE : itemsOf(d)), [task, d]);
}

const NONE: ChangeItem[] = [];

function itemsOf(d: NonNullable<Parameters<typeof countedFiles>[0]>): ChangeItem[] {
  const { files, counts } = countedFiles(d);
  if (files.length === 0) return NONE;
  const sums = files.map((f) => counts.get(f.path) ?? { added: 0, deleted: 0 });
  const items: ChangeItem[] = [
    {
      part: 'caption',
      files: files.length,
      added: sums.reduce((n, c) => n + c.added, 0),
      deleted: sums.reduce((n, c) => n + c.deleted, 0),
    },
  ];
  files.forEach((f, at) => {
    items.push({ part: 'file', at, total: files.length, path: f.path, ...(sums[at] ?? { added: 0, deleted: 0 }) });
    f.rows.forEach((row, n) => items.push({ part: 'line', at, row, n }));
  });
  return items;
}

export const changeKey = (i: ChangeItem) => (i.part === 'caption' ? 'changes' : i.part === 'file' ? `file${i.at}` : `line${i.at}:${i.n}`);

export function Caption({ i }: { i: Extract<ChangeItem, { part: 'caption' }> }) {
  const theme = useTheme();
  return (
    <View style={[s.caption, { borderColor: theme.line }]}>
      <Txt kind="meta" tone="muted" bold>{`${i.files} ${i.files === 1 ? 'FILE' : 'FILES'}`}</Txt>
      <Txt kind="sub" tone="ok" bold>{`+${i.added}`}</Txt>
      <Txt kind="sub" tone="block" bold>{`−${i.deleted}`}</Txt>
    </View>
  );
}

/** A file's name, its folder muted, its counts and its place among the files. */
export function FileHead({ i }: { i: Extract<ChangeItem, { part: 'file' }> }) {
  const theme = useTheme();
  const slash = i.path.lastIndexOf('/');
  return (
    <View style={[s.head, { backgroundColor: theme.raised, borderColor: theme.line }]}>
      <FileText size={16} color={theme.muted} />
      <Txt bold numberOfLines={1} style={s.name}>
        {i.path.slice(slash + 1)}
        {slash >= 0 && <Txt kind="sub" tone="muted" bold={false}>{`  ${i.path.slice(0, slash)}`}</Txt>}
      </Txt>
      <Txt kind="sub" tone="ok" bold>{`+${i.added}`}</Txt>
      <Txt kind="sub" tone="block" bold>{`−${i.deleted}`}</Txt>
      <Txt kind="meta" tone="muted">{`${i.at + 1} / ${i.total}`}</Txt>
    </View>
  );
}

export function ChangeRow({ i }: { i: ChangeItem }) {
  if (i.part === 'caption') return <Caption i={i} />;
  if (i.part === 'file') return <FileHead i={i} />;
  return <Line r={i.row} />;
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
  head: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    minHeight: 40,
    paddingHorizontal: SIDE,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  name: { flex: 1 },
});
