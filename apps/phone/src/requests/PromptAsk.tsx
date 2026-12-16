// A permission or a question an agent's session stands on, and its answers.
import { Check, ShieldCheck, Square, SquareCheck, SquareTerminal, X, type LucideIcon } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';
import { toolVerb } from '@handline/app-core/chat';
import { checkedKeys, questionText } from '@handline/app-core/shared';
import type { usePromptAnswer } from '@handline/app-data';
import type { Prompt, PromptOption } from '@handline/client';
import { Composer } from '#src/chat/Composer.tsx';
import { Command } from '#src/requests/ProposalAsk.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Markdown } from '#src/ui/Markdown.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

const capital = (w: string) => w.charAt(0).toUpperCase() + w.slice(1);
export const promptTitle = (p: Prompt): string => {
  if (p.kind === 'permission') return capital(toolVerb(p.tool));
  return (p.kind === 'question' && questionText(p)) || 'Question';
};

export type Answers = ReturnType<typeof usePromptAnswer>;

/** The plain yes and no of a permission; its other answers (a standing rule) are rows of the ask. */
const plain = (a: Answers, answer: 'yes' | 'no') => a.opts.find((o) => o.answer === answer && !o.rule);

export function PromptAsk({ p, a, answered }: { p: Prompt; a: Answers; answered?: () => void }) {
  const permission = p.kind === 'permission';
  const rows = permission ? a.opts.filter((o) => o !== plain(a, 'yes') && o !== plain(a, 'no')) : a.opts;
  const press = (o: PromptOption) => {
    if (a.multi) return a.toggle(o.key);
    a.send(o.key);
    answered?.();
  };
  return (
    <View style={s.ask}>
      <Txt kind="title">{promptTitle(p)}</Txt>
      {p.reason && <Markdown text={p.reason} />}
      {p.command && <Command text={p.command} />}
      {!p.command && permission && <Lines lines={p.lines} />}
      {p.options.length === 0 && <TerminalOnly />}
      {rows.length > 0 && (
        <View>
          {rows.map((o) => (
            <Choice
              key={o.key}
              label={a.label(o)}
              icon={iconOf(o, { multi: a.multi, picked: a.picked.includes(o.key) })}
              picked={a.picked.includes(o.key) || a.sending === o.key}
              off={!!a.sending}
              press={() => press(o)}
            />
          ))}
        </View>
      )}
    </View>
  );
}

const Lines = ({ lines }: { lines: string[] }) => lines.length > 0 && <Txt>{lines.join('\n')}</Txt>;

/** With no choices given, only the agent's terminal takes the answer. */
function TerminalOnly() {
  const theme = useTheme();
  return (
    <View style={s.terminal}>
      <SquareTerminal size={18} color={theme.muted} />
      <Txt kind="sub" tone="muted">
        Answer on your Mac
      </Txt>
    </View>
  );
}

function Choice({
  label,
  icon: Icon,
  picked,
  off,
  press,
}: {
  label: string;
  icon: LucideIcon | null;
  picked: boolean;
  off: boolean;
  press: () => void;
}) {
  const theme = useTheme();
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ selected: picked, disabled: off }}
      disabled={off}
      onPress={press}
      style={({ pressed }) => [s.choice, { borderColor: theme.line, opacity: pressed ? 0.5 : 1 }]}
    >
      {Icon && <Icon size={20} color={picked ? theme.link : theme.muted} />}
      <Txt style={s.fill}>{label}</Txt>
      {picked && !Icon && <Check size={20} color={theme.link} />}
    </Pressable>
  );
}

/** A box for one of several, a shield for a standing rule; none for an answer that goes at its press. */
const iconOf = (o: PromptOption, { multi, picked }: { multi: boolean; picked: boolean }): LucideIcon | null => {
  if (multi) return picked ? SquareCheck : Square;
  return o.rule ? ShieldCheck : null;
};

/** Deny and Allow for a permission; for a question, its picked answers sent together, or words of the person's own. */
export function PromptBar({ p, a, name, answered }: { p: Prompt; a: Answers; name: string; answered?: () => void }) {
  const send = (choice: Parameters<Answers['send']>[0]) => {
    a.send(choice);
    answered?.();
  };
  if (!p.options.length) return null;
  const [no, yes] = [plain(a, 'no'), plain(a, 'yes')];
  if (p.kind === 'permission')
    return (
      <View style={s.bar}>
        {no && (
          <Button label="Deny" icon={X} disabled={!!a.sending} busy={a.sending === no.key} onPress={() => send(no.key)} style={s.fill} />
        )}
        {yes && (
          <Button
            label="Allow"
            icon={Check}
            tone="primary"
            disabled={!!a.sending}
            busy={a.sending === yes.key}
            onPress={() => send(yes.key)}
            style={s.fill}
          />
        )}
      </View>
    );
  if (a.multi)
    return (
      <View style={s.bar}>
        <Button
          label="Submit"
          icon={Check}
          tone="primary"
          disabled={!a.picked.length || !!a.sending}
          onPress={() => send(checkedKeys(a.opts, a.picked))}
          style={s.fill}
        />
      </View>
    );
  if (!a.question) return null;
  return (
    <Composer
      box={`prompt:${p.id}`}
      placeholder={`Your answer to ${name}`}
      onSend={(text) => text && send({ text })}
      withPictures={false}
    />
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  ask: { gap: 14 },
  terminal: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  choice: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    minHeight: 50,
    paddingVertical: 12,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  bar: { flexDirection: 'row', gap: 10, paddingHorizontal: 16, paddingVertical: 10 },
});
