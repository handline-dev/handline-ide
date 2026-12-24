import { useNavigation } from '@react-navigation/native';
import { useLayoutEffect, useMemo, useState, type ReactNode } from 'react';
import { ChevronDown, ChevronRight, ListChecks, Pin } from 'lucide-react-native';
import { Pressable, SectionList, StyleSheet, View } from 'react-native';
import {
  ACTIVITY_WORD,
  activityOf,
  agoOrDate,
  byWorkspace,
  previewText,
  queuedBehind,
  restOfAgent,
  type Activity,
} from '@handline/app-core/shared';
import { useAgents, useDirectory, useNav } from '@handline/app-data';
import { useNow, useRest } from '@handline/app-react';
import type { AgentView } from '@handline/client';
import { useChatOrder } from '#src/chat/chatOrder.ts';
import { ReorderList, type Grip } from '#src/chat/ReorderList.tsx';
import { SwipeRow } from '#src/chat/SwipeRow.tsx';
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
  const { nav: prefs, change, togglePin } = useNav();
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
  const found = agents.filter((a) => a.name.toLowerCase().includes(want));
  const pinned = prefs.pins.flatMap((key) => found.filter((a) => a.key === key));
  const shown = found.filter((a) => !prefs.pins.includes(a.key));
  const pinnedRows = pinned.map((a) => <Row key={a.key} a={a} team={a.workspace} pinned onTogglePin={() => togglePin(a.key)} />);
  const toggle = (key: string) =>
    setFolded((was) => {
      const next = new Set(was);
      if (!next.delete(key)) next.add(key);
      return next;
    });
  const empty = read.data ? (
    <Txt tone="muted" style={s.none}>
      {want ? 'No agent by that name' : 'No agents'}
    </Txt>
  ) : (
    <Waiting failed={read.isError} retry={() => void read.refetch()} />
  );
  if (order === 'workspace') {
    const groups = byWorkspace(dir, shown).map((g) => {
      const key = g.workspace?.key ?? '';
      const all = inSavedOrder(g.agents, prefs.order, g.workspace?.lead ?? undefined);
      const items = want || !folded.has(key) ? all : [];
      return { key, title: g.workspace?.name ?? '', unread: all.reduce((n, a) => n + (a.founder_unread ?? 0), 0), items };
    });
    return (
      <ReorderList<AgentView, (typeof groups)[number]>
        slots={groups}
        top={pinned.length > 0 && <PinnedHead>{pinnedRows}</PinnedHead>}
        disabled={!!want}
        empty={empty}
        head={(g, grip, open) => (
          <TeamHead title={g.title} unread={g.unread} grip={grip} open={open && !folded.has(g.key)} toggle={() => toggle(g.key)} />
        )}
        row={(a, _g, grip) => <Row a={a} grip={grip} pinned={false} onTogglePin={() => togglePin(a.key)} />}
        onItems={(workspace, names) => change({ order: [...names, ...prefs.order.filter((n) => !names.includes(n))] })}
        onSlots={(keys) =>
          change({ workspace_order: [...keys.filter(Boolean), ...dir.workspaces.map((w) => w.key).filter((k) => !keys.includes(k))] })
        }
      />
    );
  }
  const sections = [
    ...(pinned.length ? [{ key: PINNED, title: 'Pinned', unread: 0, data: pinned, teamOf: (a: AgentView) => a.workspace }] : []),
    ...newestFirst(shown, now, pinned.length > 0),
  ];
  return (
    <SectionList
      contentInsetAdjustmentBehavior="automatic"
      keyboardDismissMode="on-drag"
      keyboardShouldPersistTaps="handled"
      style={{ backgroundColor: theme.bg }}
      sections={sections}
      stickySectionHeadersEnabled={false}
      keyExtractor={(a) => a.key}
      renderSectionHeader={({ section }) => (section.key === PINNED ? <PinnedTitle /> : section.title ? <AllTitle /> : null)}
      renderItem={({ item, section }) => (
        <Row a={item} team={section.teamOf(item)} pinned={section.key === PINNED} onTogglePin={() => togglePin(item.key)} />
      )}
      ListEmptyComponent={empty}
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
  const act = restOfAgent(activityOf(a), a.cache_until, now);
  const said = a.last_to_founder;
  return (act === 'resting' || act === 'asleep') && said ? said.at : a.state_since;
}
const later = (now: number) => (x: AgentView, y: AgentView) => Date.parse(lastAt(y, now)) - Date.parse(lastAt(x, now));

const PINNED = 'pinned';

function newestFirst(list: AgentView[], now: number, titled: boolean): Group[] {
  return [{ key: '', title: titled ? 'All' : '', unread: 0, data: [...list].sort(later(now)), teamOf: (a) => a.workspace }];
}

/** The agents as the person ordered them (the sidebar's order), the workspace's lead first, ties by name. */
function inSavedOrder(list: AgentView[], order: readonly string[], lead?: string): AgentView[] {
  const rank = (a: AgentView) => (order.indexOf(a.key) < 0 ? Infinity : order.indexOf(a.key));
  return [...list].sort((x, y) => Number(y.key === lead) - Number(x.key === lead) || rank(x) - rank(y) || x.name.localeCompare(y.name));
}

function PinnedTitle() {
  const theme = useTheme();
  return (
    <View style={s.team}>
      <Pin size={16} color={theme.muted} />
      <Txt kind="sub" tone="muted" bold>
        Pinned
      </Txt>
    </View>
  );
}

function AllTitle() {
  return (
    <View style={s.team}>
      <Txt kind="sub" tone="muted" bold>
        All
      </Txt>
    </View>
  );
}

function PinnedHead({ children }: { children: ReactNode }) {
  return (
    <View>
      <PinnedTitle />
      {children}
    </View>
  );
}

function TeamHead({ title, unread, grip, open, toggle }: { title: string; unread: number; grip: Grip; open: boolean; toggle: () => void }) {
  const theme = useTheme();
  const Chevron = open ? ChevronDown : ChevronRight;
  return (
    <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} onPress={toggle} {...grip} style={s.team}>
      <Chevron size={16} color={theme.muted} />
      <Txt kind="sub" tone="muted" bold style={s.shrink}>
        {title}
      </Txt>
      {!open && unread > 0 && (
        <View style={[s.unread, s.far, { backgroundColor: theme.accent }]}>
          <Txt kind="meta" tone="accentInk" bold style={s.count}>
            {unread}
          </Txt>
        </View>
      )}
    </Pressable>
  );
}

/** What an agent does, as its list row and its chat's header say it. */
export function useActivity(a: AgentView | undefined): Activity {
  return useRest(a ? activityOf(a) : 'asleep', a?.cache_until);
}

function Row({
  a,
  team,
  grip,
  pinned,
  onTogglePin,
}: {
  a: AgentView;
  team?: string;
  grip?: Grip;
  pinned: boolean;
  onTogglePin: () => void;
}) {
  const nav = useNavigation();
  const theme = useTheme();
  const dir = useDirectory();
  const now = useNow();
  const act = useActivity(a);
  const said = a.last_to_founder;
  const resting = act === 'resting' || act === 'asleep';
  const doing = act === 'working' ? a.doing?.text : null;
  const line = resting && said ? previewText(dir, said.text) : [ACTIVITY_WORD[act], doing].filter(Boolean).join(' · ');
  const at = resting && said ? said.at : a.state_since;
  const unread = !!a.founder_unread;
  const waiting = queuedBehind(a) ?? 0;
  return (
    <SwipeRow pinned={pinned} onToggle={onTogglePin}>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={[
          a.name,
          line,
          unread && `${a.founder_unread} unread`,
          waiting > 0 && `${waiting} ${waiting === 1 ? 'task' : 'tasks'} waiting`,
        ]
          .filter(Boolean)
          .join(', ')}
        onPress={() => nav.navigate('Chat', { agent: a.key })}
        {...grip}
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
          {(waiting > 0 || unread) && (
            <View style={s.badges}>
              {waiting > 0 && (
                <View style={s.waiting}>
                  <ListChecks size={14} color={waiting >= 10 ? theme.ink : theme.muted} />
                  <Txt kind="meta" tone={waiting >= 10 ? 'ink' : 'muted'} bold={waiting >= 10}>
                    {waiting}
                  </Txt>
                </View>
              )}
              {unread && (
                <View style={[s.unread, { backgroundColor: theme.accent }]}>
                  <Txt kind="meta" tone="accentInk" bold style={s.count}>
                    {a.founder_unread}
                  </Txt>
                </View>
              )}
            </View>
          )}
        </View>
      </Pressable>
    </SwipeRow>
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
  badges: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  waiting: { flexDirection: 'row', alignItems: 'center', gap: 3 },
  unread: { minWidth: 20, height: 20, borderRadius: 10, alignItems: 'center', justifyContent: 'center', paddingHorizontal: 6 },
  count: { lineHeight: 20 },
  far: { marginLeft: 'auto' },
});
