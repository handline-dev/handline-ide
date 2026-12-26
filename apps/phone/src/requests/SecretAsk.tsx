// An agent's ask for secrets on the phone: one line per name with its field, or "kept" with Replace, and Deny or Save under it. A
// value stays on this screen only until it is saved, then is dropped; it never reaches the agent.
import { Check, EyeOff, KeyRound, ArrowRight, Trash2, X } from 'lucide-react-native';
import { useState, type ReactNode } from 'react';
import { Pressable, StyleSheet, TextInput, View } from 'react-native';
import { secretVerb } from '@handline/app-core/requests';
import { day } from '@handline/app-core/shared';
import { secretOpen, secretValuesToSave, settledOf, useProposalAnswer, useWrite, type Settled } from '@handline/app-data';
import type { Proposal } from '@handline/client';
import { Button } from '#src/ui/Button.tsx';
import { Markdown } from '#src/ui/Markdown.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { notice } from '#src/ui/toasts.ts';
import { Txt } from '#src/ui/Txt.tsx';

type Ask = NonNullable<Proposal['secret']>;
type Name = Ask['names'][number];

/** The ask's body and its Deny and Save, which share the values typed; `answerable` off once it is answered. */
export function useSecretAsk(
  p: Proposal,
  title: string,
  answerable: boolean,
): { body: ReactNode; bar: ReactNode; saved: { at: string } | null; elsewhere: Settled | null } {
  const theme = useTheme();
  const [values, setValues] = useState<Record<string, string>>({});
  const [replacing, setReplacing] = useState<Set<string>>(() => new Set());
  const save = useWrite('proposal.secret_save');
  // Saved by this press, and when; or already ended elsewhere before it: the line that takes the buttons' place says so, and no field is left.
  const [saved, setSaved] = useState<{ at: string } | null>(null);
  const [elsewhere, setElsewhere] = useState<Settled | null>(null);
  const { asked, answer } = useProposalAnswer(p.id);
  const names = p.secret?.names ?? [];
  const open = (n: Name) => secretOpen(n, replacing);
  const deletes = p.secret ? secretVerb(p.secret) === 'delete' : false;
  // A file's text is chosen on the Mac: a phone field keeps one line.
  const ready = names.every((n) => !open(n) || (!n.file && !!values[n.name]));
  const busy = save.isPending || !!asked;
  const send = () =>
    save.mutate(
      { proposal: p.id, subject: p.subject, values: secretValuesToSave(names, values, replacing) },
      {
        onSuccess: () => {
          setValues({});
          setSaved({ at: new Date().toISOString() });
        },
        onError: (e) => setElsewhere(settledOf(e)),
      },
    );
  const deny = async () => {
    const r = await answer('reject');
    if (r.end === 'refused' && r.said) notice(r.said);
  };
  const line = (n: Name) => {
    if (n.op === 'mode')
      return (
        <View style={s.end}>
          <Txt tone="muted">{n.runs_only ? 'Agent env' : 'Hidden from agent'}</Txt>
          <ArrowRight size={14} color={theme.muted} />
          <Txt>{n.runs_only ? 'Hidden from agent' : 'Agent env'}</Txt>
        </View>
      );
    if (n.op === 'remove')
      return (
        <View style={s.end}>
          <Trash2 size={14} color={theme.block} />
          <Txt tone="block">Delete</Txt>
        </View>
      );
    if (!answerable || saved || elsewhere || !open(n))
      return (
        <View style={s.end}>
          {n.kept_at && <Txt tone="muted">kept · {day(n.kept_at)}</Txt>}
          {answerable && n.kept_at && (
            <Pressable onPress={() => setReplacing(new Set([...replacing, n.name]))} hitSlop={8}>
              <Txt tone="accentInk">Replace</Txt>
            </Pressable>
          )}
        </View>
      );
    if (n.file) return <Txt tone="muted">Choose on the Mac</Txt>;
    return (
      <TextInput
        accessibilityLabel={`${n.name} value`}
        style={[s.input, { color: theme.ink, backgroundColor: theme.raised }]}
        value={values[n.name] ?? ''}
        onChangeText={(v) => setValues((was) => ({ ...was, [n.name]: v }))}
        placeholder="Paste value"
        placeholderTextColor={theme.hint}
        secureTextEntry
        autoCapitalize="none"
        autoCorrect={false}
      />
    );
  };
  const body = (
    <View style={s.ask}>
      <View style={s.head}>
        <KeyRound size={18} color={theme.wait} />
        <Txt kind="title">{title}</Txt>
        {names.length > 0 && names.every((n) => n.runs_only) && (
          <View style={[s.tag, { backgroundColor: theme.raised }]}>
            <EyeOff size={12} color={theme.muted} />
            <Txt kind="meta" tone="muted">
              Hidden from agent
            </Txt>
          </View>
        )}
      </View>
      {p.reason && <Markdown text={p.reason} />}
      <View>
        {names.map((n) => (
          <View key={n.name} style={[s.row, { borderColor: theme.line }]}>
            <Txt style={s.name} numberOfLines={1}>
              {n.name}
            </Txt>
            {line(n)}
          </View>
        ))}
      </View>
    </View>
  );
  const bar =
    answerable && !saved && !elsewhere ? (
      <View style={s.bar}>
        <Button label="Deny" icon={X} busy={asked === 'reject'} disabled={busy} onPress={() => void deny()} style={s.fill} />
        <Button
          label={deletes ? 'Delete' : 'Save'}
          icon={deletes ? Trash2 : Check}
          tone={deletes ? 'danger' : 'primary'}
          busy={save.isPending}
          disabled={busy || !ready}
          onPress={send}
          style={s.fill}
        />
      </View>
    ) : null;
  return { body, bar, saved, elsewhere };
}

const s = StyleSheet.create({
  ask: { gap: 14 },
  head: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', gap: 8 },
  tag: { flexDirection: 'row', alignItems: 'center', gap: 4, paddingHorizontal: 6, paddingVertical: 2, borderRadius: 6 },
  row: { flexDirection: 'row', alignItems: 'center', gap: 12, minHeight: 48, borderBottomWidth: StyleSheet.hairlineWidth },
  name: { flex: 1, fontFamily: 'Menlo', fontSize: 14 },
  end: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  input: { width: 170, height: 36, borderRadius: 8, paddingHorizontal: 10, fontSize: 15 },
  fill: { flex: 1 },
  bar: { flexDirection: 'row', gap: 10, paddingHorizontal: 16, paddingVertical: 10 },
});
