// The whole change of a task: every file one after another in one scroll, a sticky header per file, a menu to jump to one.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { ListTree } from 'lucide-react-native';
import { useLayoutEffect, useMemo, useRef } from 'react';
import { ActionSheetIOS, SectionList, StyleSheet, View } from 'react-native';
import { countedFiles } from '@handline/app-core/tasks';
import { useRead } from '@handline/app-data';
import { Line } from '#src/task/FileScreen.tsx';
import { Screen, Waiting } from '#src/ui/Screen.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export function ChangesScreen({ route }: StaticScreenProps<{ task: number }>) {
  const { task } = route.params;
  const theme = useTheme();
  const nav = useNavigation();
  const list = useRef<SectionList>(null);
  const names = useRead('task.changes', { task }).data?.files;
  const asked = names?.map(({ repo, path }) => ({ repo, path })) ?? [];
  const read = useRead('task.changes', { task, files: asked }, { enabled: asked.length > 0 });
  const sections = useMemo(() => {
    if (!read.data) return [];
    const { files, counts } = countedFiles(read.data);
    return files.map((f) => ({ path: f.path, data: f.rows, ...(counts.get(f.path) ?? { added: 0, deleted: 0 }) }));
  }, [read.data]);
  const jump = () =>
    ActionSheetIOS.showActionSheetWithOptions(
      { options: [...sections.map((x) => x.path.split('/').at(-1) ?? x.path), 'Cancel'], cancelButtonIndex: sections.length },
      (n) => {
        if (n < sections.length) list.current?.scrollToLocation({ sectionIndex: n, itemIndex: 0, viewOffset: 40, animated: false });
      },
    );
  useLayoutEffect(() => {
    nav.setOptions({
      headerRightBackgroundVisible: false,
      headerRight: sections.length > 1 ? () => <ListTree size={20} color={theme.ink} onPress={jump} /> : undefined,
    });
  });
  if (!read.data)
    return (
      <Screen>
        <Waiting failed={read.isError} retry={() => void read.refetch()} />
      </Screen>
    );
  return (
    <Screen>
      <SectionList
        ref={list}
        sections={sections}
        stickySectionHeadersEnabled
        keyExtractor={(_, i) => String(i)}
        initialNumToRender={40}
        onScrollToIndexFailed={() => undefined}
        renderItem={({ item }) => <Line r={item} />}
        renderSectionHeader={({ section: x }) => (
          <View style={[s.head, { backgroundColor: theme.bg, borderColor: theme.line }]}>
            <Txt bold numberOfLines={1} style={s.name}>
              {x.path}
            </Txt>
            <Txt kind="sub" tone="ok" bold>{`+${x.added}`}</Txt>
            <Txt kind="sub" tone="block" bold>{`−${x.deleted}`}</Txt>
          </View>
        )}
      />
    </Screen>
  );
}

const s = StyleSheet.create({
  head: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    paddingHorizontal: 12,
    paddingVertical: 8,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  name: { flex: 1 },
});
