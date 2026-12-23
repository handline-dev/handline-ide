// The agent's own secrets: each by name with when it was set (a swipe removes it, a tap sets a new value or switches Hide from agent), and a form to add one. A value is typed in and saved, never shown back.
import { useState } from 'react';
import { ScrollView, StyleSheet, Switch, TextInput, View } from 'react-native';
import { day } from '@handline/app-core/shared';
import { useRead, useWrite } from '@handline/app-data';
import { SwipeRow } from '#src/agent/SwipeRow.tsx';
import { Group, Label, Line } from '#src/settings/Group.tsx';
import { Button } from '#src/ui/Button.tsx';
import { SIDE, typedInk, useTheme } from '#src/ui/theme.ts';

const NAME = /^[A-Za-z_][A-Za-z0-9_]*$/;
const keyOf = (s: { name: string; runs_only: boolean }) => `${s.runs_only ? 'run.' : ''}${s.name}`;

type Draft = { name: string; value: string; hidden: boolean; replacing: boolean };
const BLANK: Draft = { name: '', value: '', hidden: false, replacing: false };

export function SecretsList({ agent }: { agent: string }) {
  const theme = useTheme();
  const list = useRead('secrets.list', { agent }).data?.secrets;
  const remove = useWrite('secret.remove');
  const set = useWrite('secret.set');
  const mode = useWrite('secret.mode');
  const [draft, setDraft] = useState(BLANK);
  const [was, setWas] = useState(false);
  if (!list) return null;
  const own = list.filter((x) => x.scope === 'agent');
  const moved = draft.replacing && draft.hidden !== was;
  const done = () => setDraft(BLANK);
  const save = () => {
    const owner = { agent, name: draft.name, runs_only: draft.hidden };
    if (draft.value) return set.mutate({ ...owner, value: draft.value }, { onSuccess: done });
    if (moved) mode.mutate(owner, { onSuccess: done });
  };
  const replace = (x: { name: string; runs_only: boolean }) => {
    setWas(x.runs_only);
    setDraft({ name: x.name, value: '', hidden: x.runs_only, replacing: true });
  };
  const ground = { backgroundColor: theme.dark ? theme.raised : theme.bg, color: typedInk };
  return (
    <ScrollView contentContainerStyle={s.page} keyboardDismissMode="on-drag" keyboardShouldPersistTaps="handled">
      {!!own.length && (
        <Group>
          {own.map((x, i) => (
            <SwipeRow
              key={keyOf(x)}
              label={`Remove ${x.name}`}
              onRemove={() => remove.mutate({ agent, name: x.name, runs_only: x.runs_only })}
            >
              <Line
                label={x.name}
                sub={`Set ${day(x.set_at)}${x.runs_only ? ' · Hidden from agent' : ''}`}
                onPress={() => replace(x)}
                last={i === own.length - 1}
              />
            </SwipeRow>
          ))}
        </Group>
      )}
      <View style={s.form}>
        <Label text={draft.replacing ? 'NEW VALUE' : 'ADD SECRET'} />
        {!draft.replacing && (
          <TextInput
            accessibilityLabel="Secret name"
            placeholder="NAME"
            autoCapitalize="characters"
            autoCorrect={false}
            value={draft.name}
            onChangeText={(t) => setDraft({ ...draft, name: t.toUpperCase().replace(/[^A-Z0-9_]/g, '') })}
            style={[s.input, ground]}
          />
        )}
        <TextInput
          accessibilityLabel="Secret value"
          placeholder={draft.replacing ? 'Keep current value' : 'Value'}
          secureTextEntry
          autoCapitalize="none"
          autoCorrect={false}
          value={draft.value}
          onChangeText={(t) => setDraft({ ...draft, value: t })}
          style={[s.input, ground]}
        />
        <Group>
          <Line
            label="Hide from agent"
            end={<Switch value={draft.hidden} onValueChange={(v) => setDraft({ ...draft, hidden: v })} trackColor={{ true: theme.ok }} />}
            last
          />
        </Group>
        <Button
          label="Save"
          tone="primary"
          busy={set.isPending || mode.isPending}
          disabled={!NAME.test(draft.name) || !(draft.value || moved)}
          onPress={save}
        />
        {draft.replacing && <Button label="Cancel" onPress={done} />}
      </View>
    </ScrollView>
  );
}

const s = StyleSheet.create({
  page: { gap: 24, paddingHorizontal: SIDE, paddingTop: 12, paddingBottom: 32 },
  form: { gap: 12 },
  input: { borderRadius: 14, paddingHorizontal: 16, paddingVertical: 12, fontSize: 17 },
});
