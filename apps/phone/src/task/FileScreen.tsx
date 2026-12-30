// A file a text names: what the task changed in it, else the file itself as the agent has it.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { Image } from 'expo-image';
import { useLayoutEffect } from 'react';
import { ActivityIndicator, FlatList, StyleSheet, Text, View } from 'react-native';
import { countedFiles, type DiffRow } from '@handline/app-core/tasks';
import { useFile, useRead, why } from '@handline/app-data';
import { changedFile, pathOf } from '#src/task/filePath.ts';
import { Screen, Waiting } from '#src/ui/Screen.tsx';
import { SkeletonLine } from '#src/ui/Skeleton.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { LINE_HEIGHT, Txt } from '#src/ui/Txt.tsx';

type Params = { path: string; task?: number; agent?: string };
const isPicture = (path: string) => /\.(?:png|jpe?g|gif|webp)$/i.test(pathOf(path));
const NONE = 0; // no task: the read is off

export function FileScreen({ route }: StaticScreenProps<Params>) {
  const { path, task, agent } = route.params;
  const nav = useNavigation();
  const all = useRead('task.changes', { task: task ?? NONE }, { enabled: task !== undefined });
  const changed = changedFile(all.data?.files ?? [], path);
  const name = pathOf(changed?.path ?? path)
    .split('/')
    .at(-1);
  const { added, deleted } = changed ?? {};
  useLayoutEffect(() => {
    nav.setOptions({
      title: name,
      headerRightBackgroundVisible: false,
      headerRight: added === undefined ? undefined : () => <Counts added={added} deleted={deleted ?? 0} />,
    }); // the stack's options, not typed by the list of screens
  }, [nav, name, added, deleted]);
  if (task !== undefined && all.isPending)
    return (
      <Screen>
        <Waiting failed={false} retry={() => undefined}>
          {isPicture(path) ? <PictureWait /> : <CodeShape />}
        </Waiting>
      </Screen>
    );
  if (changed && task !== undefined) return <Change task={task} repo={changed.repo} path={changed.path} />;
  return isPicture(path) ? <Picture agent={agent ?? null} path={pathOf(path)} /> : <Plain agent={agent} path={pathOf(path)} />;
}

function Counts({ added, deleted }: { added: number; deleted: number }) {
  return (
    <View style={s.counts}>
      <Txt kind="sub" tone="ok" bold>{`+${added}`}</Txt>
      <Txt kind="sub" tone="block" bold>{`−${deleted}`}</Txt>
    </View>
  );
}

function Change({ task, repo, path }: { task: number; repo: string; path: string }) {
  const read = useRead('task.changes', { task, files: [{ repo, path }] });
  const d = read.data;
  const file = d && countedFiles({ ...d, files: d.files.filter((f) => f.repo === repo && f.path === path) }).files[0];
  return <Rows rows={file?.rows} failed={read.isError} retry={() => void read.refetch()} />;
}

function Plain({ agent, path }: { agent?: string; path: string }) {
  const read = useRead('file.read', { path, ...(agent && { agent }) });
  if (read.isError)
    return (
      <Screen>
        <View style={s.middle}>
          <Txt tone="muted" style={s.said}>
            {why(read.error)}
          </Txt>
        </View>
      </Screen>
    );
  const rows = read.data?.text.split('\n').map((text, i): DiffRow => ({ kind: 'ctx', newNo: i + 1, text }));
  return <Rows rows={rows} failed={false} retry={() => void read.refetch()} />;
}

function Picture({ agent, path }: { agent: string | null; path: string }) {
  const f = useFile({ agent, path });
  return (
    <Screen>
      {f.kind === 'drawn' ? (
        <Image source={{ uri: f.url }} style={s.fill} contentFit="contain" accessibilityLabel={path} />
      ) : (
        <Waiting failed={f.kind !== 'loading'} retry={f.retry}>
          <PictureWait />
        </Waiting>
      )}
    </Screen>
  );
}

const SIGN: Record<DiffRow['kind'], string> = { add: '+', del: '−', ctx: ' ', hunk: ' ', meta: ' ' };

function Rows({ rows, failed, retry }: { rows?: DiffRow[]; failed: boolean; retry: () => void }) {
  return (
    <Screen>
      {rows ? (
        <FlatList data={rows} keyExtractor={(_, i) => String(i)} initialNumToRender={40} renderItem={({ item }) => <Line r={item} />} />
      ) : (
        <Waiting failed={failed} retry={retry}>
          <CodeShape />
        </Waiting>
      )}
    </Screen>
  );
}

/** Lines of code to come: how far each is set in, and its width as a percentage; an empty one has none. */
// prettier-ignore
const CODE: [number, number][] = [
  [0, 62], [0, 48], [0, 0], [0, 70], [16, 54], [16, 78], [32, 44], [32, 66], [16, 12], [16, 58], [0, 6], [0, 0], [0, 56],
  [16, 72], [16, 40], [32, 62], [32, 50], [16, 10], [0, 6], [0, 0], [0, 66], [16, 46], [16, 74], [16, 34], [0, 6],
];

/** A file while it loads: line numbers, and lines set in as code is. */
export const CodeShape = () => (
  <View accessibilityLabel="Loading">
    {CODE.map(([inset, width], i) => (
      <View key={i} style={s.line}>
        <View style={[s.no, s.noShape]}>
          <SkeletonLine width={16} kind="code" />
        </View>
        <View style={[s.fill, { paddingLeft: inset + 14 }]}>{width > 0 && <SkeletonLine width={`${width}%`} kind="code" />}</View>
      </View>
    ))}
  </View>
);

const PictureWait = () => <ActivityIndicator style={s.fill} accessibilityLabel="Loading" />;

export function Line({ r }: { r: DiffRow }) {
  const theme = useTheme();
  const hue = r.kind === 'add' ? theme.ok : r.kind === 'del' ? theme.block : null;
  const quiet = r.kind === 'hunk' || r.kind === 'meta';
  return (
    <View style={[s.line, hue ? { backgroundColor: `${hue}22` } : quiet && { backgroundColor: theme.raised }]}>
      <Text style={[s.mono, s.no, { color: theme.muted }]}>{r.newNo ?? r.oldNo ?? ''}</Text>
      <Text style={[s.mono, { color: hue ?? theme.muted }]}>{SIGN[r.kind]}</Text>
      <Text selectable style={[s.mono, s.fill, { color: quiet ? theme.muted : theme.ink }]}>
        {r.text || ' '}
      </Text>
    </View>
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  middle: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: 24 },
  said: { textAlign: 'center' },
  counts: { flexDirection: 'row', gap: 6 },
  line: { flexDirection: 'row', gap: 6, paddingRight: 10, paddingVertical: 1 },
  mono: { fontFamily: 'Menlo', fontSize: 12.5, lineHeight: LINE_HEIGHT.code },
  no: { width: 42, textAlign: 'right' },
  noShape: { alignItems: 'flex-end' },
});
