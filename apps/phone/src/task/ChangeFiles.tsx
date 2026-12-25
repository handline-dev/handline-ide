// The files of a change as a sheet over its diff: runs by folder, each file's counts, a check on the one at the top, a filter.
import { StackActions, useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { Check, Search, X } from 'lucide-react-native';
import { useEffect, useRef, useState } from 'react';
import { Pressable, SectionList, StyleSheet, TextInput, View } from 'react-native';
import { fileGroups } from '@handline/app-core/tasks';
import { RoundButton, TextButton } from '#src/ui/Button.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** Tells the diff a pick is new even when it is the same file again. */
let stamps = 0;
const nextStamp = () => ++stamps;

export type ChangeFile = { path: string; added: number; deleted: number };

/** "+12 −3" with a side that is zero left out. */
export function Counts({ added, deleted }: { added: number; deleted: number }) {
  return (
    <View style={s.counts}>
      {added > 0 && <Txt kind="sub" tone="ok">{`+${added}`}</Txt>}
      {deleted > 0 && <Txt kind="sub" tone="block">{`−${deleted}`}</Txt>}
    </View>
  );
}

export function ChangeFiles({ route }: StaticScreenProps<{ task: number; files: ChangeFile[]; current: number }>) {
  const { task, files, current } = route.params;
  const nav = useNavigation();
  const theme = useTheme();
  const list = useRef<SectionList>(null);
  const [filter, setFilter] = useState('');
  const groups = fileGroups(
    files.map((f) => f.path),
    filter,
  );
  const sections = groups.map((g) => ({ dir: g.dir, data: g.files }));
  const total = files.reduce((n, f) => ({ added: n.added + f.added, deleted: n.deleted + f.deleted }), { added: 0, deleted: 0 });
  const shown = groups.reduce((n, g) => n + g.files.length, 0);
  const title = filter.trim() ? `${shown} of ${files.length} files` : `${files.length} files`;
  useEffect(() => {
    const sectionIndex = groups.findIndex((g) => g.files.some((f) => f.at === current));
    if (sectionIndex < 0) return;
    const itemIndex = groups[sectionIndex].files.findIndex((f) => f.at === current);
    const timer = setTimeout(() => list.current?.scrollToLocation({ sectionIndex, itemIndex, animated: false, viewPosition: 0 }), 50);
    return () => clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only where the sheet opens
  }, []);
  const pick = (at: number) => nav.dispatch(StackActions.popTo('Changes', { task, at, stamp: nextStamp() }));
  return (
    <View style={[s.sheet, { backgroundColor: theme.bg }]}>
      <View style={s.head}>
        <Txt kind="head" accessibilityRole="header" style={s.title}>
          {title}
        </Txt>
        {!filter.trim() && <Counts {...total} />}
        <RoundButton label="Close" icon={X} size={32} onPress={() => nav.goBack()} />
      </View>
      <View style={[s.field, { backgroundColor: theme.raised }]}>
        <Search size={16} color={theme.hint} />
        <TextInput
          accessibilityLabel="Filter files"
          style={[s.input, { color: theme.ink }]}
          value={filter}
          onChangeText={setFilter}
          placeholder="Filter files"
          placeholderTextColor={theme.hint}
          autoCapitalize="none"
          autoCorrect={false}
          clearButtonMode="while-editing"
          returnKeyType="search"
        />
      </View>
      {shown === 0 ? (
        <View style={s.none}>
          <Txt tone="muted">No file matches</Txt>
          <TextButton label="Clear" onPress={() => setFilter('')} />
        </View>
      ) : (
        <SectionList
          ref={list}
          style={s.list}
          sections={sections}
          automaticallyAdjustKeyboardInsets
          keyboardShouldPersistTaps="handled"
          keyboardDismissMode="on-drag"
          stickySectionHeadersEnabled={false}
          keyExtractor={(f) => f.path}
          onScrollToIndexFailed={() => undefined}
          renderSectionHeader={({ section }) =>
            section.dir ? (
              <Txt kind="meta" tone="muted" numberOfLines={1} style={s.dir}>
                {section.dir}
              </Txt>
            ) : null
          }
          renderItem={({ item, index, section }) => {
            const file = files[item.at];
            const here = item.at === current;
            return (
              <Pressable
                accessibilityRole="button"
                accessibilityState={{ selected: here }}
                onPress={() => pick(item.at)}
                style={({ pressed }) => [s.row, { opacity: pressed ? 0.5 : 1 }]}
              >
                <View style={s.mark}>{here && <Check size={18} color={theme.accent} />}</View>
                <View
                  style={[
                    s.rowBody,
                    index < section.data.length - 1 && { borderBottomColor: theme.line, borderBottomWidth: StyleSheet.hairlineWidth },
                  ]}
                >
                  <Txt numberOfLines={1} bold={here} style={s.name}>
                    {item.name}
                  </Txt>
                  <Counts added={file.added} deleted={file.deleted} />
                </View>
              </Pressable>
            );
          }}
        />
      )}
    </View>
  );
}

const s = StyleSheet.create({
  sheet: { flex: 1, overflow: 'hidden' },
  list: { flex: 1 },
  head: { flexDirection: 'row', alignItems: 'center', gap: 10, paddingHorizontal: SIDE, paddingTop: 20, paddingBottom: 8 },
  title: { flexShrink: 1 },
  counts: { flexDirection: 'row', gap: 6, flexShrink: 0 },
  field: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    height: 36,
    marginHorizontal: SIDE,
    marginBottom: 4,
    paddingHorizontal: 10,
    borderRadius: 10,
  },
  input: { flex: 1, fontSize: 17, padding: 0 },
  dir: { paddingHorizontal: SIDE, paddingTop: 14, paddingBottom: 4 },
  row: { flexDirection: 'row', alignItems: 'center', height: 44 },
  mark: { width: 44, alignItems: 'center' },
  rowBody: { flex: 1, height: 44, flexDirection: 'row', alignItems: 'center', gap: 8, paddingRight: SIDE },
  name: { flex: 1 },
  none: { alignItems: 'center', gap: 4, paddingTop: 40 },
});
