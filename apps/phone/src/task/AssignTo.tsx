// The sheet of agents to give a task to: this task's people first, the holder checked. From the box it picks who the next comment hands it
// to; from the task's menu it hands it over at once, with no comment.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { Check } from 'lucide-react-native';
import { useState } from 'react';
import { FlatList, Pressable, StyleSheet, TextInput, View } from 'react-native';
import { ownerOf } from '@handline/app-core/shared';
import { assignGroups } from '@handline/app-core/tasks';
import { useAgents, useDirectory, useNameOf, useTask, useWrite, why } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { setAssignTo } from '#src/task/assignTo.ts';
import { Face } from '#src/ui/Face.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';
import { notice } from '#src/ui/toasts.ts';

export function AssignTo({ route }: StaticScreenProps<{ task: number; now?: boolean }>) {
  const { task, now = false } = route.params;
  const nav = useNavigation();
  const theme = useTheme();
  const me = useMe();
  const dir = useDirectory();
  const nameOf = useNameOf();
  const t = useTask(task).data;
  const agents = useAgents().data?.agents ?? [];
  const edit = useWrite('task.edit');
  const [find, setFind] = useState('');
  if (!t) return null;
  const holder = ownerOf(dir, t.to);
  const groups = assignGroups(t, agents, { me, own: (k) => ownerOf(dir, k) });
  const worked = new Set(groups.find((g) => g.key === 'acted')?.names);
  const names = [holder, ...groups.flatMap((g) => g.names)];
  const want = find.trim().toLowerCase();
  const shown = names.filter((n) => !want || nameOf(n).toLowerCase().includes(want));
  const pick = (name: string) => {
    nav.goBack();
    if (!now) return setAssignTo(task, name === holder ? null : name);
    if (name !== holder) edit.mutate({ task, owner: name }, { onError: (e) => notice(why(e)) });
  };
  return (
    // Kept as a view of its own: flattened away, the sheet finds the list itself and lays it over the title and the search.
    <View collapsable={false} style={s.sheet}>
      <Txt kind="head" style={s.title}>
        Assign to
      </Txt>
      <TextInput
        accessibilityLabel="Search"
        placeholder="Search"
        placeholderTextColor={theme.hint}
        autoCapitalize="none"
        autoCorrect={false}
        value={find}
        onChangeText={setFind}
        style={[s.search, { backgroundColor: theme.raised, color: theme.ink }]}
      />
      <FlatList
        data={shown}
        keyExtractor={(n) => n}
        automaticallyAdjustKeyboardInsets
        keyboardShouldPersistTaps="handled"
        renderItem={({ item }) => (
          <Pressable
            accessibilityRole="button"
            onPress={() => pick(item)}
            style={({ pressed }) => [s.row, pressed && { backgroundColor: theme.press }]}
          >
            <Face who={item} size={36} />
            <View style={s.words}>
              <Txt>{nameOf(item)}</Txt>
              {(item === holder || worked.has(item)) && (
                <Txt kind="meta" tone="muted">
                  {item === holder ? 'Has it now' : 'Wrote on it'}
                </Txt>
              )}
            </View>
            {item === holder && <Check size={18} color={theme.link} />}
          </Pressable>
        )}
      />
    </View>
  );
}

const s = StyleSheet.create({
  sheet: { flex: 1, paddingTop: 20 },
  title: { paddingHorizontal: SIDE, paddingBottom: 12 },
  search: { marginHorizontal: SIDE, marginBottom: 8, borderRadius: 10, paddingHorizontal: 12, paddingVertical: 9, fontSize: 17 },
  row: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingHorizontal: SIDE, paddingVertical: 8 },
  words: { flex: 1 },
});
