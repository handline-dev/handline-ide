import { ListChecks } from 'lucide-react-native';
import { Animated, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { activityOf, agoOrDate, previewText, queuedBehind } from '@handline/app-core/shared';
import { useDirectory } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import type { AgentView } from '@handline/client';
import { useSheetDrag } from '#src/town/useSheetDrag.ts';
import { Face } from '#src/ui/Face.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

const HANDLE = 28;
const ROW = 60;
const PEEK_ROWS = 3;

/** Whether the agent has spoken to the person and it is not yet answered or read. */
export const spoke = (a: AgentView) => (a.founder_unread ?? 0) > 0 || activityOf(a) === 'you';

/** A pull-up sheet over the bottom of the scene: collapsed, the agents who spoke to the person; pulled up, every agent of the workspace. */
export function TownSheet({ agents, height, onOpen }: { agents: readonly AgentView[]; height: number; onOpen: (agent: string) => void }) {
  const theme = useTheme();
  const speakers = agents.filter(spoke).length;
  const peek = HANDLE + Math.max(1, Math.min(speakers, PEEK_ROWS)) * ROW;
  const full = Math.max(peek, Math.round(height * 0.72));
  const rest = full - peek;
  const { shift, open, handlers } = useSheetDrag(rest);
  const now = useNow();
  const dir = useDirectory();
  const tint = theme.dark ? '#1c1c1ee6' : '#ffffffe6';
  return (
    <Animated.View
      style={[s.sheet, { height: full, backgroundColor: tint, transform: [{ translateY: shift }] }]}
      accessibilityLabel="Agents"
    >
      <View
        {...handlers}
        style={s.handleBox}
        accessibilityRole="adjustable"
        accessibilityLabel={open ? 'Collapse agents' : 'Expand agents'}
      >
        <View style={[s.handle, { backgroundColor: theme.line }]} />
      </View>
      <ScrollView scrollEnabled={open} style={s.list} contentContainerStyle={s.content}>
        {speakers === 0 && (
          <Txt tone="muted" style={s.none}>
            No one has written to you
          </Txt>
        )}
        {agents.map((a) => {
          const said = a.last_to_founder;
          const line = said ? previewText(dir, said.text) : (a.doing?.text ?? '');
          const unread = spoke(a);
          const waiting = queuedBehind(a) ?? 0;
          return (
            <Pressable
              key={a.key}
              accessibilityRole="button"
              accessibilityLabel={[a.name, line, unread && 'unread', waiting > 0 && `${waiting} tasks waiting`].filter(Boolean).join(', ')}
              onPress={() => onOpen(a.key)}
              style={({ pressed }) => [s.row, { borderColor: theme.line }, pressed && { backgroundColor: theme.press }]}
            >
              <View style={[s.dot, unread && { backgroundColor: theme.accent }]} />
              <Face who={a.key} size={40} />
              <View style={s.words}>
                <Txt bold={unread} numberOfLines={1}>
                  {a.name}
                </Txt>
                <Txt kind="sub" tone={unread ? 'ink' : 'muted'} numberOfLines={1}>
                  {line}
                </Txt>
              </View>
              <View style={s.end}>
                {!!said && (
                  <Txt kind="meta" tone="muted">
                    {agoOrDate(said.at, now)}
                  </Txt>
                )}
                {waiting > 0 && (
                  <View style={s.waiting}>
                    <ListChecks size={14} color={waiting >= 10 ? theme.ink : theme.muted} />
                    <Txt kind="meta" tone={waiting >= 10 ? 'ink' : 'muted'} bold={waiting >= 10}>
                      {waiting}
                    </Txt>
                  </View>
                )}
              </View>
            </Pressable>
          );
        })}
      </ScrollView>
    </Animated.View>
  );
}

const s = StyleSheet.create({
  sheet: { position: 'absolute', left: 0, right: 0, bottom: 0, borderTopLeftRadius: 16, borderTopRightRadius: 16, overflow: 'hidden' },
  handleBox: { height: HANDLE, alignItems: 'center', justifyContent: 'center' },
  handle: { width: 36, height: 5, borderRadius: 3 },
  list: { flex: 1 },
  content: { paddingBottom: 8 },
  none: { height: ROW, paddingHorizontal: SIDE, textAlignVertical: 'center', lineHeight: ROW },
  row: {
    height: ROW,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    paddingRight: SIDE,
    paddingLeft: 6,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  dot: { width: 8, height: 8, borderRadius: 4 },
  words: { flex: 1 },
  end: { alignItems: 'flex-end', gap: 2 },
  waiting: { flexDirection: 'row', alignItems: 'center', gap: 3 },
});
