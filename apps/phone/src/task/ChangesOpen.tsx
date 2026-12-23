// The change of a task under its ask: a caption with the totals, then one row per file with the hunks it changed.
// A tap opens that file's diff on its own page.
import { useNavigation } from '@react-navigation/native';
import { ChevronRight, FileText } from 'lucide-react-native';
import { useMemo } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { countedFiles } from '@handline/app-core/tasks';
import { useRead } from '@handline/app-data';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export type ChangeItem =
  | { part: 'caption'; files: number; added: number; deleted: number }
  | { part: 'file'; at: number; task: number; path: string; added: number; deleted: number; hunks: string[] };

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
  const items: ChangeItem[] = [
    {
      part: 'caption',
      files: files.length,
      added: sums.reduce((n, c) => n + c.added, 0),
      deleted: sums.reduce((n, c) => n + c.deleted, 0),
    },
  ];
  files.forEach((f, at) => {
    const hunks = f.rows.filter((r) => r.kind === 'hunk').map((r) => hunkLabel(r.text));
    items.push({ part: 'file', at, task, path: f.path, hunks, ...(sums[at] ?? { added: 0, deleted: 0 }) });
  });
  return items;
}

/** `@@ -3,5 +10,8 @@ name` as `L10 name`: where the hunk starts in the new file and what it sits in. */
function hunkLabel(text: string): string {
  const m = /^@@ -\d+(?:,\d+)? \+(?<line>\d+)(?:,\d+)? @@\s*(?<name>.*)$/.exec(text);
  const { line, name } = m?.groups ?? {};
  return line ? `L${line}${name ? `  ${name}` : ''}` : text;
}

const SHOWN_HUNKS = 3;

export const changeKey = (i: ChangeItem) => (i.part === 'caption' ? 'changes' : `file${i.at}`);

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

/** A file's name, its folder muted, its counts and the hunks it changed; a tap opens its diff. */
export function FileHead({ i }: { i: Extract<ChangeItem, { part: 'file' }> }) {
  const theme = useTheme();
  const nav = useNavigation();
  const slash = i.path.lastIndexOf('/');
  const more = i.hunks.length - SHOWN_HUNKS;
  return (
    <Pressable
      accessibilityRole="button"
      onPress={() => nav.navigate('File', { path: i.path, task: i.task })}
      style={[s.head, { borderColor: theme.line }]}
    >
      <View style={s.top}>
        <FileText size={16} color={theme.muted} />
        <Txt bold numberOfLines={1} style={s.name}>
          {i.path.slice(slash + 1)}
          {slash >= 0 && <Txt kind="sub" tone="muted" bold={false}>{`  ${i.path.slice(0, slash)}`}</Txt>}
        </Txt>
        <Txt kind="sub" tone="ok" bold>{`+${i.added}`}</Txt>
        <Txt kind="sub" tone="block" bold>{`−${i.deleted}`}</Txt>
        <ChevronRight size={16} color={theme.muted} />
      </View>
      {i.hunks.slice(0, SHOWN_HUNKS).map((h, n) => (
        <Txt key={n} kind="meta" tone="muted" numberOfLines={1} style={s.hunk}>
          {h}
        </Txt>
      ))}
      {more > 0 && <Txt kind="meta" tone="muted" style={s.hunk}>{`+${more} more`}</Txt>}
    </Pressable>
  );
}

export function ChangeRow({ i }: { i: ChangeItem }) {
  return i.part === 'caption' ? <Caption i={i} /> : <FileHead i={i} />;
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
    gap: 4,
    minHeight: 44,
    paddingHorizontal: SIDE,
    paddingVertical: 10,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  top: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  name: { flex: 1 },
  hunk: { paddingLeft: 24 },
});
