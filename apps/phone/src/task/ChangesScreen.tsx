// The whole change of a task: every file one after another in one scroll, a sticky header per file, a menu to jump to one.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { ListTree } from 'lucide-react-native';
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef } from 'react';
import { SectionList, StyleSheet, useWindowDimensions, View } from 'react-native';
import { countedFiles } from '@handline/app-core/tasks';
import { useRead } from '@handline/app-data';
import { diffLayout } from '#src/task/diffLayout.ts';
import { Counts } from '#src/task/ChangeFiles.tsx';
import { CodeShape, Line } from '#src/task/FileScreen.tsx';
import { BarButton } from '#src/ui/BarButton.tsx';
import { Screen, Waiting } from '#src/ui/Screen.tsx';
import { SkeletonLine } from '#src/ui/Skeleton.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

const VISIBLE = { itemVisiblePercentThreshold: 1 };

export function ChangesScreen({ route }: StaticScreenProps<{ task: number; at?: number; stamp?: number }>) {
  const { task, at, stamp } = route.params;
  const theme = useTheme();
  const nav = useNavigation();
  const list = useRef<SectionList>(null);
  const names = useRead('task.changes', { task }).data?.files;
  const asked = names?.map(({ repo, path }) => ({ repo, path })) ?? [];
  const read = useRead('task.changes', { task, files: asked }, { enabled: asked.length > 0 });
  const sections = useMemo(() => {
    if (!read.data) return [];
    const { files, counts } = countedFiles(read.data);
    return files.map((f, at) => ({ at, path: f.path, data: f.rows, ...(counts.get(f.path) ?? { added: 0, deleted: 0 }) }));
  }, [read.data]);
  const top = useRef(0);
  // Fixed for the list's life: it does not take a new one.
  const seen = useCallback(({ viewableItems }: { viewableItems: { section?: { at: number } }[] }) => {
    const at = viewableItems.flatMap((v) => (v.section ? [v.section.at] : []));
    if (at.length) top.current = Math.min(...at);
  }, []);
  const jump = () =>
    nav.navigate('ChangeFiles', {
      task,
      files: sections.map((x) => ({ path: x.path, added: x.added, deleted: x.deleted })),
      current: top.current,
    });
  const { width } = useWindowDimensions();
  const { getItemLayout } = useMemo(() => diffLayout(sections, Math.floor((width - 80) / 7.5)), [sections, width]);
  const goTo = (target: number) => list.current?.scrollToLocation({ sectionIndex: target, itemIndex: 0, viewOffset: 44, animated: false });
  useEffect(() => {
    if (at === undefined || sections.length <= at) return;
    // A wrapped line is taller than laid out, so the file is a little off: go again once the lines around it are drawn.
    const again = [0, 150, 400].map((ms) => setTimeout(() => goTo(at), ms));
    return () => again.forEach(clearTimeout);
  }, [at, stamp, sections.length]);
  useLayoutEffect(() => {
    nav.setOptions({
      headerRightBackgroundVisible: false,
      headerRight:
        sections.length > 1
          ? () => (
              <BarButton label="Files" onPress={jump}>
                <ListTree size={20} color={theme.ink} />
              </BarButton>
            )
          : undefined,
    });
  });
  if (!read.data)
    return (
      <Screen>
        <Waiting failed={read.isError} retry={() => void read.refetch()}>
          <View style={[s.head, { borderColor: theme.line }]}>
            <View style={s.name}>
              <SkeletonLine width="72%" />
            </View>
            <SkeletonLine width={56} kind="sub" />
          </View>
          <CodeShape />
        </Waiting>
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
        getItemLayout={getItemLayout}
        viewabilityConfig={VISIBLE}
        onViewableItemsChanged={seen}
        renderItem={({ item }) => <Line r={item} />}
        renderSectionHeader={({ section: x }) => (
          <View style={[s.head, { backgroundColor: theme.bg, borderColor: theme.line }]}>
            <Txt bold numberOfLines={1} style={s.name}>
              {x.path}
            </Txt>
            <Counts added={x.added} deleted={x.deleted} />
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
