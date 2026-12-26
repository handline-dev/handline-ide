// The lines over a task's comment box: the names an @ offers, and Assign with who the comment reaches.
import { useNavigation } from '@react-navigation/native';
import { Eye, UserRound, X } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';
import { ownerOf, refsIn, toRefs } from '@handline/app-core/shared';
import { useAgents, useDirectory, useNameOf } from '@handline/app-data';
import type { TaskDetail } from '@handline/client';
import { setAssignTo } from '#src/task/assignTo.ts';
import { Face } from '#src/ui/Face.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** A task's parties, for the @ list: who acts on it now, its turns, its owner, who it answers to, who opened it, who held or passed it,
 *  then whoever wrote on it, newest first. */
const parties = (t: TaskDetail): string[] => [
  ...new Set([
    ...(t.acting ? [t.acting] : []),
    ...[...(t.turns ?? [])].reverse().map((x) => x.agent),
    t.to,
    t.asker,
    t.from,
    ...[...t.timeline]
      .reverse()
      .filter((e) => e.kind === 'handoff' || e.kind === 'turn')
      .flatMap((e) => e.who.split('→').map((x) => x.trim())),
    ...[...t.comments].reverse().map((m) => m.author),
  ]),
];

const AT = /(?:^|\s)@(?<q>[\w.-]*)$/;
/** Whether a name starts with the typed letters, as a whole or at one of its parts (web-settings at settings). */
const starts = (word: string, q: string) =>
  word
    .toLowerCase()
    .split(/[-._]/)
    .some((part) => part.startsWith(q));

/** The agents an @ at the end of the words offers, this task's people first; empty while no @ is being typed. */
function useMentions(t: TaskDetail, text: string): string[] {
  const dir = useDirectory();
  const nameOf = useNameOf();
  const agents = useAgents().data?.agents ?? [];
  const q = AT.exec(text)?.groups?.q;
  if (q === undefined) return [];
  const first = [...new Set(parties(t).map((k) => ownerOf(dir, k)))];
  const rank = (k: string) => {
    const i = first.indexOf(k);
    return i < 0 ? first.length : i;
  };
  return agents
    .filter((a) => !a.hired_from && (!q || starts(nameOf(a.key), q.toLowerCase())))
    .map((a) => a.key)
    .sort((x, y) => rank(x) - rank(y))
    .slice(0, 5);
}

/** The names right above the box; a tap puts the name in the words. */
export function MentionList({ t, text, setText }: { t: TaskDetail; text: string; setText: (text: string) => void }) {
  const theme = useTheme();
  const nameOf = useNameOf();
  const names = useMentions(t, text);
  return (
    <>
      {names.map((key) => (
        <Pressable
          key={key}
          accessibilityRole="button"
          onPress={() => setText(text.replace(/@[\w.-]*$/, `@${nameOf(key)} `))}
          style={({ pressed }) => [s.name, pressed && { backgroundColor: theme.press }]}
        >
          <Face who={key} size={28} />
          <Txt>{nameOf(key)}</Txt>
        </Pressable>
      ))}
    </>
  );
}

/** Who a comment reaches by its own words: the agents it names, or whoever gets it when it names none. */
export function useReach(t: TaskDetail, text: string, to: string | null): string[] {
  const dir = useDirectory();
  const known = (useAgents().data?.agents ?? []).map((a) => a.key);
  const named = [...new Set(refsIn(toRefs(dir, text)).filter((n) => known.includes(n)))];
  return [...new Set((named.length ? named : [to ?? t.to]).map((k) => ownerOf(dir, k)))];
}

/** "Assign" on the left, who the comment reaches on the right; after a pick the left reads "Assign to <name> ×". */
export function AssignLine({ t, to, reach }: { t: TaskDetail; to: string | null; reach: string[] }) {
  const nav = useNavigation();
  const theme = useTheme();
  const nameOf = useNameOf();
  const tone = to ? theme.link : theme.muted;
  return (
    <View style={s.line}>
      <Pressable accessibilityRole="button" onPress={() => nav.navigate('AssignTo', { task: t.id })} style={s.side} hitSlop={6}>
        <UserRound size={14} color={tone} />
        <Txt kind="meta" style={{ color: tone }}>
          {to ? `Assign to ${nameOf(to)}` : 'Assign'}
        </Txt>
      </Pressable>
      {to && (
        <Pressable accessibilityRole="button" accessibilityLabel="Keep the assignee" hitSlop={10} onPress={() => setAssignTo(t.id, null)}>
          <X size={14} color={theme.muted} />
        </Pressable>
      )}
      <View style={s.reach}>
        <Eye size={13} color={theme.muted} />
        <Txt kind="meta" tone="muted" numberOfLines={1}>
          {reach.map(nameOf).join(', ')}
        </Txt>
      </View>
    </View>
  );
}

const s = StyleSheet.create({
  name: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingHorizontal: SIDE, paddingVertical: 8, marginHorizontal: -12 },
  line: { flexDirection: 'row', alignItems: 'center', gap: 8, paddingHorizontal: 4 },
  side: { flexDirection: 'row', alignItems: 'center', gap: 4 },
  reach: { flex: 1, flexDirection: 'row', alignItems: 'center', justifyContent: 'flex-end', gap: 4 },
});
