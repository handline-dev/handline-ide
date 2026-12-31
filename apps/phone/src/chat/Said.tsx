// A message or a reply in a chat: the person's on the right in a bubble, the agent's as plain text.
import { AlertCircle, ArrowRight, CalendarClock, CornerDownRight, RotateCw, Trash2 } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';
import { SCHEDULE_SENDER, scheduledText } from '@handline/app-core/chat';
import { maybeRanNote, previewText, tickLevel } from '@handline/app-core/shared';
import { useDirectory, useNameOf } from '@handline/app-data';
import type { ChatMessage, TranscriptItem } from '@handline/client';
import { HeldMenu } from '#src/chat/HeldMenu.tsx';
import { ListenPill, listenTo } from '#src/chat/Listen.tsx';
import { MessageMenu } from '#src/chat/MessageMenu.tsx';
import type { Reply } from '#src/chat/reply.ts';
import { chatLayout } from '#src/chat/Shapes.tsx';
import { Ticks } from '#src/chat/Ticks.tsx';
import { Unfold, useFold } from '#src/chat/Unfold.tsx';
import { FileLinks } from '#src/ui/FileLinks.tsx';
import { Markdown } from '#src/ui/Markdown.tsx';
import { Thumbs } from '#src/ui/Pictures.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** A message's words without the references to its pictures, which are drawn beside them. */
const wordsOf = (m: ChatMessage) =>
  m.parts
    ? m.parts
        .flatMap((p) => ('text' in p ? [p.text] : []))
        .join('')
        .trim()
    : m.body;

interface Resend {
  retry: (id: number) => void;
  discard: (id: number) => void;
  sendNow: (id: number) => void;
  cancel: (id: number) => Promise<unknown>;
}

/** What a line of the chat does with what it answers and what answers it. */
export interface Replies {
  /** Reference: the next message answers `to`. */
  answer: (to: Reply) => void;
  /** Goes to the message another one answers. */
  jump: (to: Pick<Reply, 'kind' | 'id'>) => void;
}

interface Props {
  m: ChatMessage;
  mine: boolean;
  resend: Resend;
  replies: Replies;
  ran?: TranscriptItem;
}

export function Message({ m, mine, resend, replies, ran }: Props) {
  const theme = useTheme();
  const text = wordsOf(m);
  const files = m.attachments ?? [];
  const pictures = files.filter((f) => f.mime.startsWith('image/')).map((f) => f.id);
  const failed = m.state === 'failed';
  // Mine, not yet with the agent (behind an open prompt or a running turn): dashed until it goes.
  const { level, held: kept } = tickLevel(m);
  const held = mine && !failed && kept;
  const answers = m.parent != null ? m.parent_text : m.parent_item?.text;
  const toAnswered = () => {
    if (m.parent != null) replies.jump({ kind: 'message', id: m.parent });
    else if (m.parent_item) replies.jump({ kind: 'item', id: m.parent_item.id });
  };
  const key = `message:${m.id}`;
  const body = (
    <View style={[s.said, mine ? s.mine : s.whole, !failed && !held && [s.lifted, { backgroundColor: theme.bg }]]}>
      {answers !== undefined && <Answers text={answers} onPress={toAnswered} />}
      {(!!text || pictures.length > 0) && (
        <View
          style={[
            s.said,
            mine && [chatLayout.bubble, held ? [s.held, { borderColor: theme.muted }] : { backgroundColor: theme.accentWash }],
            failed && s.faint,
          ]}
        >
          {!!text && <Markdown text={text} selectable={false} />}
          <Thumbs ids={pictures} width={120} going={mine && !failed && level === 0} />
        </View>
      )}
      <FileLinks files={files.map((f) => ({ ...f, size: f.bytes }))} />
      {ran && <Output of={ran} />}
      {!mine && !!text && <ListenPill id={key} />}
      {mine && !failed && <Ticks level={level} />}
      {mine && m.receipt?.state === 'unknown' && (
        <Txt kind="meta" tone="block">
          {maybeRanNote(text)}
        </Txt>
      )}
    </View>
  );
  if (held)
    return (
      <HeldMenu text={text} onSend={() => resend.sendNow(m.id)} onCancel={() => resend.cancel(m.id)} style={s.place}>
        {body}
      </HeldMenu>
    );
  if (!failed)
    return (
      <MessageMenu
        text={text}
        onReference={m.id > 0 ? () => replies.answer({ kind: 'message', id: m.id, text }) : undefined}
        onListen={mine ? undefined : () => listenTo(key, text)}
        style={[s.menu, mine && s.place]}
      >
        {body}
      </MessageMenu>
    );
  return (
    <View style={s.failed}>
      <View style={s.beside}>
        <AlertCircle size={20} color={theme.block} accessibilityLabel="Not sent" />
        <View style={s.shrink}>{body}</View>
      </View>
      {!!m.sending_reason && <Txt kind="sub" tone="block">{`Not sent: ${m.sending_reason}`}</Txt>}
      <View style={s.resend}>
        <Small label="Retry" icon={RotateCw} onPress={() => resend.retry(m.id)} />
        <Small label="Discard" icon={Trash2} onPress={() => resend.discard(m.id)} />
      </View>
    </View>
  );
}

function Small({ label, icon: Icon, onPress }: { label: string; icon: typeof RotateCw; onPress: () => void }) {
  const theme = useTheme();
  return (
    <Pressable accessibilityRole="button" hitSlop={6} onPress={onPress} style={[s.small, { backgroundColor: theme.raised }]}>
      <Icon size={15} color={theme.ink} />
      <Txt kind="sub">{label}</Txt>
    </Pressable>
  );
}

/** The words it answers, above it; a tap goes to them. */
function Answers({ text, onPress }: { text?: string; onPress: () => void }) {
  const theme = useTheme();
  const dir = useDirectory();
  const shown = previewText(dir, text) || 'An earlier message';
  return (
    <Pressable accessibilityRole="button" hitSlop={8} onPress={onPress} style={s.answers}>
      <CornerDownRight size={14} color={theme.muted} />
      <Txt kind="meta" tone="muted" numberOfLines={1} style={s.shrink}>
        {shown}
      </Txt>
    </Pressable>
  );
}

/** What the agent said in its own turn, not as a message: the same words and the same menu. */
export function Said({ i, replies }: { i: TranscriptItem; replies: Replies }) {
  const text = i.text ?? '';
  const theme = useTheme();
  const key = `item:${i.id}`;
  return (
    <MessageMenu
      text={text}
      onReference={() => replies.answer({ kind: 'item', id: i.id, text })}
      onListen={() => listenTo(key, text)}
      style={s.menu}
    >
      <View style={[s.said, s.whole, s.lifted, { backgroundColor: theme.bg }]}>
        <Markdown text={text} selectable={false} />
        <ListenPill id={key} />
      </View>
    </MessageMenu>
  );
}

/** What a command typed in the chat printed. */
export function Output({ of }: { of: TranscriptItem }) {
  const theme = useTheme();
  const text = [of.stdout, of.stderr].filter(Boolean).join('\n').trim();
  if (!text) return null;
  return (
    <View style={[s.output, { backgroundColor: theme.codeBg }]}>
      <Txt kind="meta" selectable style={[s.mono, { color: theme.codeInk }]}>
        {text}
      </Txt>
    </View>
  );
}

/** What the agent said to another, or a message typed at it on a schedule: one quiet line, whole once pressed. */
export function Aside({ m }: { m: ChatMessage }) {
  const theme = useTheme();
  const dir = useDirectory();
  const nameOf = useNameOf();
  const { open, toggle } = useFold(`aside:${m.id}`);
  const scheduled = m.from === SCHEDULE_SENDER;
  const text = scheduled ? scheduledText(m.body) : m.body;
  const Icon = scheduled ? CalendarClock : ArrowRight;
  return (
    <View>
      <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} hitSlop={8} onPress={toggle} style={s.answers}>
        <Icon size={15} color={theme.muted} />
        <Txt kind="sub" tone="muted" numberOfLines={1} style={s.shrink}>
          <Txt kind="sub" tone="muted" bold>
            {scheduled ? 'Scheduled' : nameOf(m.to)}
          </Txt>
          {!open && `  ${previewText(dir, text)}`}
        </Txt>
      </Pressable>
      <Unfold open={open}>
        <View style={s.opened}>
          <Markdown text={text} />
        </View>
      </Unfold>
    </View>
  );
}

const s = StyleSheet.create({
  shrink: { flexShrink: 1 },
  said: { gap: 8 },
  mine: { alignItems: 'flex-end' },
  /** An agent's: its menu would shrink it to its words, and a code box in it with them. */
  whole: { width: '100%' },
  /** Where a message of mine stands in its row. */
  place: { alignSelf: 'flex-end', maxWidth: '86%' },
  /** The menu lifts a message over the chat: it has its own ground and a margin there, which `menu` takes back in the row. */
  lifted: { padding: 8 },
  menu: { margin: -8 },
  faint: { opacity: 0.55 },
  held: { borderWidth: 1, borderStyle: 'dashed' },
  failed: { gap: 8, alignItems: 'flex-end' },
  beside: { flexDirection: 'row', alignItems: 'center', gap: 8, maxWidth: '92%' },
  resend: { flexDirection: 'row', gap: 8 },
  small: { flexDirection: 'row', alignItems: 'center', gap: 6, height: 34, borderRadius: 17, paddingHorizontal: 12 },
  answers: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  opened: { paddingTop: 8 },
  output: { borderRadius: 10, padding: 12, alignSelf: 'stretch' },
  mono: { fontFamily: 'Menlo' },
});
