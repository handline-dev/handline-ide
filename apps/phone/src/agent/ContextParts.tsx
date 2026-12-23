// What the agent is: its role and standing context (edited here, in force from its next fresh start), its memory notes and its lessons, the last two removable by a swipe.
import { useState, type ReactNode } from 'react';
import { ScrollView, StyleSheet, TextInput } from 'react-native';
import { day } from '@handline/app-core/shared';
import { useAgentContext, useAgentMemory, useLessons, useWrite } from '@handline/app-data';
import { SwipeRow } from '#src/agent/SwipeRow.tsx';
import { Group, Line } from '#src/settings/Group.tsx';
import { Button } from '#src/ui/Button.tsx';
import { SIDE, typedInk, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export type Context = 'role' | 'base';

/** The role's or the standing context's whole text in a box, with Save. */
export function ContextEditor({ agent, part }: { agent: string; part: Context }) {
  const theme = useTheme();
  const saved = useAgentContext(agent).data?.[part]?.text ?? '';
  const set = useWrite('agent.context.set', agent);
  const [text, setText] = useState<string>();
  const shown = text ?? saved;
  return (
    <ScrollView contentContainerStyle={s.page} keyboardDismissMode="on-drag" keyboardShouldPersistTaps="handled">
      <TextInput
        multiline
        value={shown}
        onChangeText={setText}
        accessibilityLabel={part === 'role' ? 'Role' : 'Standing context'}
        style={[s.box, { color: typedInk, backgroundColor: theme.dark ? theme.raised : theme.bg }]}
      />
      <Button
        label="Save"
        tone="primary"
        busy={set.isPending}
        disabled={shown.trim() === saved.trim()}
        onPress={() => set.mutate({ agent, [part]: shown }, { onSuccess: () => setText(undefined) })}
      />
    </ScrollView>
  );
}

/** Its memory notes, each removable. */
export function MemoryList({ agent }: { agent: string }) {
  const notes = useAgentMemory(agent).data?.notes;
  const remove = useWrite('agent.memory.remove', agent);
  if (!notes) return null;
  return (
    <Rows empty={!notes.length}>
      {notes.map((n, i) => (
        <SwipeRow key={n.file} label={`Remove ${n.name}`} onRemove={() => remove.mutate({ agent, name: n.file })}>
          <Line label={n.name} sub={n.description || n.body} last={i === notes.length - 1} />
        </SwipeRow>
      ))}
    </Rows>
  );
}

/** Its lessons, oldest first as the daemon gives them, each removable. */
export function LessonList({ agent }: { agent: string }) {
  const items = useLessons(agent).data?.items;
  const remove = useWrite('lesson.remove');
  if (!items) return null;
  return (
    <Rows empty={!items.length}>
      {items.map((l, i) => (
        <SwipeRow key={l.id} label="Remove this lesson" onRemove={() => remove.mutate({ id: l.id })}>
          <Line
            label={l.text}
            sub={[l.task != null && `Sent back on T${l.task}`, day(l.created_at)].filter(Boolean).join(' · ')}
            last={i === items.length - 1}
          />
        </SwipeRow>
      ))}
    </Rows>
  );
}

/** A list of lines in one group, or None yet. */
export function Rows({ empty, children }: { empty: boolean; children: ReactNode }) {
  return (
    <ScrollView contentContainerStyle={s.page}>
      {empty ? (
        <Txt tone="muted" style={s.none}>
          None yet
        </Txt>
      ) : (
        <Group>{children}</Group>
      )}
    </ScrollView>
  );
}

const s = StyleSheet.create({
  page: { gap: 16, paddingHorizontal: SIDE, paddingTop: 12, paddingBottom: 32 },
  box: { minHeight: 240, borderRadius: 22, padding: 16, fontSize: 17, lineHeight: 23, textAlignVertical: 'top' },
  none: { textAlign: 'center', paddingTop: 24 },
});
