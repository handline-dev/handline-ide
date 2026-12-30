// What the chats draw while they load: the rows' own padding, gaps and line heights, with grey bars where the words go.
import { StyleSheet, View } from 'react-native';
import { linesHeight, SkeletonLine, SkeletonMark, SkeletonProse } from '#src/ui/Skeleton.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';

/** How a chat's lines and its bubbles stand; the chat and its shape both use it. */
export const chatLayout = StyleSheet.create({
  content: { paddingVertical: 12 },
  row: { paddingHorizontal: SIDE, paddingVertical: 8 },
  bubble: { borderRadius: 20, paddingHorizontal: 14, paddingVertical: 9 },
});

/** How a row of the agents' list and the title over a group of them stand. */
export const agentLayout = StyleSheet.create({
  team: { flexDirection: 'row', alignItems: 'center', gap: 6, paddingHorizontal: SIDE, paddingTop: 20, paddingBottom: 6 },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    paddingHorizontal: SIDE,
    paddingVertical: 11,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  words: { flex: 1, gap: 1 },
});

/** The person's words as a bubble (its width in percent, and its lines), an agent's as lines of text. */
const CHAT: ({ mine: number; lines: number } | { said: number[] })[] = [
  { said: [90, 72] },
  { mine: 58, lines: 1 },
  { said: [92, 84, 96, 58] },
  { mine: 46, lines: 1 },
  { said: [88, 94, 40] },
  { said: [96, 82, 90, 66] },
  { mine: 72, lines: 2 },
  { said: [90, 97, 85, 93, 48] },
];

/** A chat, filled from its end as the real one opens. */
export function ChatShape() {
  const theme = useTheme();
  return (
    <View accessibilityLabel="Loading" style={[chatLayout.content, s.chat]}>
      {CHAT.map((r, i) => (
        <View key={i} style={chatLayout.row}>
          {'said' in r ? (
            <SkeletonProse widths={r.said} />
          ) : (
            <View style={[chatLayout.bubble, s.mine, { width: `${r.mine}%`, backgroundColor: theme.line }]}>
              <View style={{ height: linesHeight('prose', r.lines) }} />
            </View>
          )}
        </View>
      ))}
    </View>
  );
}

/** Each agent's name and line, in percent. */
const AGENTS = [
  [34, 82],
  [26, 64],
  [40, 90],
  [30, 56],
  [24, 74],
  [36, 86],
  [28, 60],
  [32, 78],
] as const;

/** The agents' list. `head`: a title stands over the first of them. */
export function AgentsShape({ head }: { head: boolean }) {
  const theme = useTheme();
  return (
    <View accessibilityLabel="Loading" style={s.wide}>
      {head && (
        <View style={agentLayout.team}>
          <SkeletonLine width={84} kind="sub" />
        </View>
      )}
      {AGENTS.map(([name, line]) => (
        <View key={name} style={[agentLayout.row, { borderColor: theme.line }]}>
          <SkeletonMark size={40} />
          <View style={agentLayout.words}>
            <SkeletonLine width={`${name}%`} />
            <SkeletonLine width={`${line}%`} kind="sub" />
          </View>
          <View style={s.when}>
            <SkeletonLine width={28} kind="meta" />
          </View>
        </View>
      ))}
    </View>
  );
}

const s = StyleSheet.create({
  wide: { alignSelf: 'stretch' },
  chat: { flex: 1, justifyContent: 'flex-end', overflow: 'hidden' },
  mine: { alignSelf: 'flex-end' },
  when: { alignSelf: 'flex-start' },
});
