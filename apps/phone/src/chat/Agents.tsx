import { useNavigation } from '@react-navigation/native';
import { useLayoutEffect, useMemo, useState } from 'react';
import { Pressable, SectionList, StyleSheet, View } from 'react-native';
import { ACTIVITY_WORD, activityOf, agoOrDate, byWorkspace, previewText, restOf, type Activity } from '@handline/app-core/shared';
import { useAgents, useDirectory } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import type { AgentView } from '@handline/client';
import { Face } from '#src/ui/Face.tsx';
import { Waiting } from '#src/ui/Screen.tsx';
import { SIDE, useTheme, type Theme } from '#src/ui/theme.ts';
import { useLost } from '#src/ui/Toast.tsx';
import { Txt } from '#src/ui/Txt.tsx';

/** Every agent, by workspace; a search narrows them by name. */
export function Agents() {
  const nav = useNavigation();
  const read = useAgents();
  const dir = useDirectory();
  const theme = useTheme();
  const lost = useLost();
  const [find, setFind] = useState('');
  // A helper reads as its agent, which has its own row.
  const agents = useMemo(() => (read.data?.agents ?? []).filter((a) => !a.hired_from), [read.data]);
  const count = agents.length;
  useLayoutEffect(() => {
    nav.setOptions({
      headerSearchBarOptions: {
        placeholder: count ? `Search ${count} agents` : 'Search agents',
        placement: 'stacked',
        hideWhenScrolling: false,
        autoCapitalize: 'none',
        onChangeText: (e: { nativeEvent: { text: string } }) => setFind(e.nativeEvent.text),
      },
    }); // the options of this screen's own stack, which the app's list of screens does not type
  }, [nav, count]);
  const want = find.trim().toLowerCase();
  const sections = byWorkspace(
    dir,
    agents.filter((a) => a.name.toLowerCase().includes(want)),
  ).map((g) => ({ key: g.workspace?.key ?? '', title: g.workspace?.name ?? '', data: g.agents }));
  return (
    <SectionList
      contentInsetAdjustmentBehavior="automatic"
      keyboardDismissMode="on-drag"
      keyboardShouldPersistTaps="handled"
      style={{ backgroundColor: theme.bg }}
      contentContainerStyle={lost && s.dim}
      sections={sections}
      stickySectionHeadersEnabled={false}
      keyExtractor={(a) => a.key}
      renderSectionHeader={({ section }) => (
        <Txt kind="sub" tone="muted" bold style={s.team}>
          {section.title}
        </Txt>
      )}
      renderItem={({ item }) => <Row a={item} />}
      ListEmptyComponent={
        read.data ? (
          <Txt tone="muted" style={s.none}>
            {want ? 'No agent by that name' : 'No agents'}
          </Txt>
        ) : (
          <Waiting failed={read.isError} retry={() => void read.refetch()} />
        )
      }
    />
  );
}

/** A state's dot colour; its word always stands beside it. */
export const dotColour = (act: Activity, t: Theme): string =>
  act === 'working' || act === 'waking' ? t.ok : act === 'you' ? t.wait : act === 'error' ? t.block : t.idle;

/** What an agent does, as its list row and its chat's header say it. */
export function useActivity(a: AgentView | undefined): Activity {
  const now = useNow();
  const act = a ? activityOf(a) : 'asleep';
  return restOf(act, { warm: !!a?.cache_until && Date.parse(a.cache_until) > now });
}

function Row({ a }: { a: AgentView }) {
  const nav = useNavigation();
  const theme = useTheme();
  const dir = useDirectory();
  const now = useNow();
  const act = useActivity(a);
  const said = a.last_to_founder;
  const resting = act === 'resting' || act === 'asleep';
  const doing = act === 'working' ? (a.doing?.text ?? (a.task && `T${a.task.id}`)) : null;
  const line = resting && said ? previewText(dir, said.text) : [ACTIVITY_WORD[act], doing].filter(Boolean).join(' · ');
  const at = resting && said ? said.at : a.state_since;
  const unread = !!a.founder_unread;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={[a.name, line, unread && `${a.founder_unread} unread`].filter(Boolean).join(', ')}
      onPress={() => nav.navigate('Chat', { agent: a.key })}
      style={({ pressed }) => [s.row, { borderColor: theme.line }, pressed && { backgroundColor: theme.press }]}
    >
      <Face who={a.key} size={40} />
      <View style={s.words}>
        <Txt bold={unread} numberOfLines={1}>
          {a.name}
        </Txt>
        <View style={s.line}>
          {!(resting && said) && <View style={[s.dot, { backgroundColor: dotColour(act, theme) }]} />}
          <Txt kind="sub" tone={unread ? 'ink' : 'muted'} numberOfLines={1} style={s.shrink}>
            {line}
          </Txt>
        </View>
      </View>
      <View style={s.end}>
        <Txt kind="meta" tone="muted">
          {agoOrDate(at, now)}
        </Txt>
        {unread && (
          <View style={[s.unread, { backgroundColor: theme.accent }]}>
            <Txt kind="meta" tone="accentInk" bold style={s.count}>
              {a.founder_unread}
            </Txt>
          </View>
        )}
      </View>
    </Pressable>
  );
}

const s = StyleSheet.create({
  dim: { opacity: 0.45 },
  team: { paddingHorizontal: SIDE, paddingTop: 20, paddingBottom: 6 },
  none: { textAlign: 'center', paddingVertical: 48 },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    paddingHorizontal: SIDE,
    paddingVertical: 11,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  words: { flex: 1, gap: 1 },
  line: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  shrink: { flexShrink: 1 },
  dot: { width: 8, height: 8, borderRadius: 4 },
  end: { alignItems: 'flex-end', gap: 4 },
  unread: { minWidth: 20, height: 20, borderRadius: 10, alignItems: 'center', justifyContent: 'center', paddingHorizontal: 6 },
  count: { lineHeight: 20 },
});
