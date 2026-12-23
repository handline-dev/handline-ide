import { useNavigation } from '@react-navigation/native';
import { useLayoutEffect, useMemo, useState } from 'react';
import { ChevronDown, ChevronRight } from 'lucide-react-native';
import { Pressable, SectionList, StyleSheet, View } from 'react-native';
import { ACTIVITY_WORD, activityOf, agoOrDate, byWorkspace, previewText, restOf, type Activity } from '@handline/app-core/shared';
import { useAgents, useDirectory } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import type { AgentView } from '@handline/client';
import { useChatOrder } from '#src/chat/chatOrder.ts';
import { Face } from '#src/ui/Face.tsx';
import { Waiting } from '#src/ui/Screen.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** Every agent, the latest conversation first or by workspace; a search narrows them by name. */
export function Agents() {
  const nav = useNavigation();
  const read = useAgents();
  const dir = useDirectory();
  const theme = useTheme();
  const now = useNow();
  const [find, setFind] = useState('');
  const order = useChatOrder();
  const [folded, setFolded] = useState<ReadonlySet<string>>(new Set());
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
  const shown = agents.filter((a) => a.name.toLowerCase().includes(want));
  const sections = order === 'newest' ? newestFirst(shown, now) : byTeam(dir, shown, { now, folded: want ? new Set() : folded });
  const toggle = (key: string) =>
    setFolded((was) => {
      const next = new Set(was);
      if (!next.delete(key)) next.add(key);
      return next;
    });
  return (
    <SectionList
      contentInsetAdjustmentBehavior="automatic"
      keyboardDismissMode="on-drag"
      keyboardShouldPersistTaps="handled"
      style={{ backgroundColor: theme.bg }}
      sections={sections}
      stickySectionHeadersEnabled={false}
      keyExtractor={(a) => a.key}
      renderSectionHeader={({ section }) =>
        section.title ? <TeamHead section={section} open={!folded.has(section.key)} toggle={() => toggle(section.key)} /> : null
      }
      renderItem={({ item, section }) => <Row a={item} team={order === 'newest' ? section.teamOf(item) : undefined} />}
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

interface Group {
  key: string;
  title: string;
  unread: number;
  data: AgentView[];
  teamOf: (a: AgentView) => string | undefined;
}

/** When an agent's row says it last spoke: what it said to the person, else since when it has been as it is. */
function lastAt(a: AgentView, now: number): string {
  const act = restOf(activityOf(a), { warm: !!a.cache_until && Date.parse(a.cache_until) > now });
  const said = a.last_to_founder;
  return (act === 'resting' || act === 'asleep') && said ? said.at : a.state_since;
}
const later = (now: number) => (x: AgentView, y: AgentView) => Date.parse(lastAt(y, now)) - Date.parse(lastAt(x, now));

function newestFirst(list: AgentView[], now: number): Group[] {
  return [{ key: '', title: '', unread: 0, data: [...list].sort(later(now)), teamOf: (a) => a.workspace }];
}

function byTeam(
  dir: ReturnType<typeof useDirectory>,
  list: AgentView[],
  { now, folded }: { now: number; folded: ReadonlySet<string> },
): Group[] {
  const groups = byWorkspace(dir, list).map((g) => {
    const data = [...g.agents].sort(later(now));
    const key = g.workspace?.key ?? '';
    return { key, title: g.workspace?.name ?? '', unread: data.reduce((n, a) => n + (a.founder_unread ?? 0), 0), all: data };
  });
  const top = (g: { all: AgentView[] }) => Date.parse(lastAt(g.all[0], now));
  return groups
    .sort((x, y) => top(y) - top(x))
    .map((g) => ({ key: g.key, title: g.title, unread: g.unread, data: folded.has(g.key) ? [] : g.all, teamOf: () => undefined }));
}

function TeamHead({ section, open, toggle }: { section: Group; open: boolean; toggle: () => void }) {
  const theme = useTheme();
  const Chevron = open ? ChevronDown : ChevronRight;
  return (
    <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} onPress={toggle} style={s.team}>
      <Chevron size={16} color={theme.muted} />
      <Txt kind="sub" tone="muted" bold style={s.shrink}>
        {section.title}
      </Txt>
      {!open && section.unread > 0 && (
        <View style={[s.unread, s.far, { backgroundColor: theme.accent }]}>
          <Txt kind="meta" tone="accentInk" bold style={s.count}>
            {section.unread}
          </Txt>
        </View>
      )}
    </Pressable>
  );
}

/** What an agent does, as its list row and its chat's header say it. */
export function useActivity(a: AgentView | undefined): Activity {
  const now = useNow();
  const act = a ? activityOf(a) : 'asleep';
  return restOf(act, { warm: !!a?.cache_until && Date.parse(a.cache_until) > now });
}

function Row({ a, team }: { a: AgentView; team?: string }) {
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
          {!!team && <Txt kind="sub" tone="muted" bold={false}>{`  ${dir.workspaces.find((w) => w.key === team)?.name ?? ''}`}</Txt>}
        </Txt>
        <View style={s.line}>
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
  team: { flexDirection: 'row', alignItems: 'center', gap: 6, paddingHorizontal: SIDE, paddingTop: 20, paddingBottom: 6 },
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
  end: { alignItems: 'flex-end', gap: 4 },
  unread: { minWidth: 20, height: 20, borderRadius: 10, alignItems: 'center', justifyContent: 'center', paddingHorizontal: 6 },
  count: { lineHeight: 20 },
  far: { marginLeft: 'auto' },
});
