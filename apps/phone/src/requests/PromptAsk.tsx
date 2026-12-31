// A permission or a question an agent's session stands on, and its answers.
import {
  Check,
  ChevronRight,
  MessageSquare,
  ShieldCheck,
  Circle,
  CircleCheck,
  SquareTerminal,
  X,
  type LucideIcon,
} from 'lucide-react-native';
import { Image, Pressable, StyleSheet, View } from 'react-native';
import { checkedKeys, promptHead } from '@handline/app-core/shared';
import { useAppIcon, type Choice as Given, type usePromptAnswer } from '@handline/app-data';
import type { Prompt, PromptOption } from '@handline/client';
import { Composer } from '#src/chat/Composer.tsx';
import { Command } from '#src/requests/ProposalAsk.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Markdown } from '#src/ui/Markdown.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export type Answers = ReturnType<typeof usePromptAnswer>;

/** A standing yes: a rule for an exact command, or a capture's app kept for all agents. */
const standing = (o: PromptOption) => !!o.rule || o.key === 'always';

/** The plain yes and no of a permission; its other answers (a standing yes) are rows of the ask. */
const plain = (a: Answers, answer: 'yes' | 'no') => a.opts.find((o) => o.answer === answer && !standing(o));

/** `ended`: it waits no more, with what was answered here: its choices stay, the given one marked, and take no press. `chat`: the
 *  asking agent's chat, a row under the command (in Requests; a chat's own card would lead to itself). */
export function PromptAsk({
  p,
  a,
  ended,
  chat,
}: {
  p: Prompt;
  a: Answers;
  ended?: { given: Given | undefined };
  chat?: { name: string; open: () => void };
}) {
  const permission = p.kind === 'permission';
  const head = promptHead(p);
  // A permission's reason is its title; what it wants to do goes under it.
  const capture = p.source === 'capture';
  const under = permission && p.reason && !capture ? head.verb : null;
  const rows = permission ? a.opts.filter((o) => o !== plain(a, 'yes') && o !== plain(a, 'no')) : a.opts;
  const given = [ended?.given ?? a.sending].flat();
  const isPicked = (o: PromptOption) => given.includes(o.key) || (!ended && a.picked.includes(o.key));
  return (
    <View style={s.ask}>
      {capture && p.app ? <CaptureTitle app={p.app} /> : under ? <Markdown text={head.title} /> : <Txt kind="title">{head.title}</Txt>}
      {under && <Txt tone="muted">{under}</Txt>}
      {(!permission || capture) && p.reason && <Markdown text={p.reason} />}
      {p.command && !capture && <Command text={p.command} />}
      {!p.command && permission && <Lines lines={p.lines} />}
      {chat && <ChatRow name={chat.name} open={chat.open} />}
      {p.options.length === 0 && !ended && <TerminalOnly />}
      {rows.length > 0 && (
        <View>
          {rows.map((o) => (
            <Choice
              key={o.key}
              label={a.label(o)}
              icon={iconOf(o, { multi: a.multi, picked: isPicked(o) })}
              picked={isPicked(o)}
              off={!!a.sending || !!ended}
              dim={!!ended && !isPicked(o)}
              press={() => (a.multi ? a.toggle(o.key) : a.send(o.key))}
            />
          ))}
        </View>
      )}
    </View>
  );
}

/** Capture, the app's icon, its name. */
function CaptureTitle({ app }: { app: { bundle: string; name: string } }) {
  const icon = useAppIcon(app.bundle);
  return (
    <View style={s.capture}>
      <Txt kind="title">Capture</Txt>
      {icon && <Image source={{ uri: icon }} style={s.icon} />}
      <Txt kind="title">{app.name}</Txt>
    </View>
  );
}

const Lines = ({ lines }: { lines: string[] }) => lines.length > 0 && <Txt>{lines.join('\n')}</Txt>;

function ChatRow({ name, open }: { name: string; open: () => void }) {
  const theme = useTheme();
  return (
    <Pressable
      accessibilityRole="button"
      onPress={open}
      style={({ pressed }) => [s.choice, s.chat, { borderColor: theme.line, opacity: pressed ? 0.5 : 1 }]}
    >
      <MessageSquare size={20} color={theme.muted} />
      <Txt style={s.fill}>{`Open ${name}'s chat`}</Txt>
      <ChevronRight size={20} color={theme.muted} />
    </Pressable>
  );
}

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
  dim,
  press,
}: {
  label: string;
  icon: LucideIcon | null;
  picked: boolean;
  off: boolean;
  /** Not the one given, once it is answered. */
  dim: boolean;
  press: () => void;
}) {
  const theme = useTheme();
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ selected: picked, disabled: off }}
      disabled={off}
      onPress={press}
      style={({ pressed }) => [s.choice, { borderColor: theme.line, opacity: pressed || dim ? 0.5 : 1 }]}
    >
      {Icon && <Icon size={20} color={picked ? theme.link : theme.muted} />}
      <Txt style={s.fill}>{label}</Txt>
      {picked && !Icon && <Check size={20} color={theme.link} />}
    </Pressable>
  );
}

/** A box for one of several, a shield for a standing rule; none for an answer that goes at its press. */
const iconOf = (o: PromptOption, { multi, picked }: { multi: boolean; picked: boolean }): LucideIcon | null => {
  if (multi) return picked ? CircleCheck : Circle;
  return standing(o) ? ShieldCheck : null;
};

/** Deny and Allow for a permission; for a question, its picked answers sent together, or words of the person's own. `name`: who asks,
 *  left out in that agent's own chat. */
export function PromptBar({ p, a, name }: { p: Prompt; a: Answers; name?: string }) {
  if (!p.options.length) return null;
  const [no, yes] = [plain(a, 'no'), plain(a, 'yes')];
  if (p.kind === 'permission')
    return (
      <View style={s.bar}>
        {no && (
          <Button
            label={p.source === 'capture' ? a.label(no) : 'Deny'}
            icon={X}
            disabled={!!a.sending}
            busy={a.sending === no.key}
            onPress={() => a.send(no.key)}
            style={s.fill}
          />
        )}
        {yes && (
          <Button
            label={p.source === 'capture' ? a.label(yes) : 'Allow'}
            icon={Check}
            tone="primary"
            disabled={!!a.sending}
            busy={a.sending === yes.key}
            onPress={() => a.send(yes.key)}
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
          busy={!!a.sending}
          disabled={!a.picked.length}
          onPress={() => a.send(checkedKeys(a.opts, a.picked))}
          style={s.fill}
        />
      </View>
    );
  if (!a.question) return null;
  return (
    <Composer
      box={`prompt:${p.id}`}
      placeholder={name ? `Your answer to ${name}` : 'Answer'}
      onSend={(text) => void (text && a.send({ text }))}
      withPictures={false}
    />
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  ask: { gap: 14 },
  capture: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  icon: { width: 24, height: 24 },
  terminal: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  choice: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    minHeight: 50,
    paddingVertical: 12,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  chat: { borderTopWidth: StyleSheet.hairlineWidth },
  bar: { flexDirection: 'row', gap: 10, paddingHorizontal: 16, paddingVertical: 10 },
});
