// A message or a reply in a chat: the person's on the right in a bubble, the agent's as plain text.
import { AlertCircle, ArrowRight, CalendarClock, CornerDownRight, RotateCw, Trash2 } from 'lucide-react-native';
import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { SCHEDULE_SENDER, scheduledText } from '@handline/app-core/chat';
import { maybeRanNote, previewText, tickLevel } from '@handline/app-core/shared';
import { useDirectory, useNameOf } from '@handline/app-data';
import type { ChatMessage, TranscriptItem } from '@handline/client';
import { HeldMenu } from '#src/chat/HeldMenu.tsx';
import { ListenMenu, ListenPill } from '#src/chat/Listen.tsx';
import { Ticks } from '#src/chat/Ticks.tsx';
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

export function Message({ m, mine, resend, ran }: { m: ChatMessage; mine: boolean; resend: Resend; ran?: TranscriptItem }) {
  const theme = useTheme();
  const text = wordsOf(m);
  const files = m.attachments ?? [];
  const pictures = files.filter((f) => f.mime.startsWith('image/')).map((f) => f.id);
  const failed = m.state === 'failed';
  // Mine, not yet with the agent (behind an open prompt or a running turn): dashed until it goes.
  const { level, held: kept } = tickLevel(m);
  const held = mine && !failed && kept;
  const answers = m.parent != null ? m.parent_text : m.parent_item?.text;
  const body = (
    <View style={[s.said, mine ? s.mine : s.whole, mine && !failed && !held && s.place]}>
      {answers !== undefined && <Answers text={answers} />}
      {(!!text || pictures.length > 0) && (
        <View
          style={[
            s.said,
            mine && [s.bubble, held ? [s.held, { borderColor: theme.muted }] : { backgroundColor: theme.accentWash }],
            failed && s.faint,
          ]}
        >
          {!!text && <Markdown text={text} />}
          <Thumbs ids={pictures} width={120} />
        </View>
      )}
      <FileLinks files={files.map((f) => ({ ...f, size: f.bytes }))} />
      {ran && <Output of={ran} />}
      {!mine && !!text && <ListenPill id={`message:${m.id}`} />}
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
    return mine || !text ? (
      body
    ) : (
      <ListenMenu id={`message:${m.id}`} text={text}>
        {body}
      </ListenMenu>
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

/** The words it answers, above it. */
function Answers({ text }: { text?: string }) {
  const theme = useTheme();
  const dir = useDirectory();
  const shown = previewText(dir, text) || 'An earlier message';
  return (
    <View style={s.answers}>
      <CornerDownRight size={14} color={theme.muted} />
      <Txt kind="meta" tone="muted" numberOfLines={1} style={s.shrink}>
        {shown}
      </Txt>
    </View>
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
  const [open, setOpen] = useState(false);
  const scheduled = m.from === SCHEDULE_SENDER;
  const text = scheduled ? scheduledText(m.body) : m.body;
  const Icon = scheduled ? CalendarClock : ArrowRight;
  return (
    <View style={s.aside}>
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ expanded: open }}
        hitSlop={8}
        onPress={() => setOpen(!open)}
        style={s.answers}
      >
        <Icon size={15} color={theme.muted} />
        <Txt kind="sub" tone="muted" numberOfLines={1} style={s.shrink}>
          <Txt kind="sub" tone="muted" bold>
            {scheduled ? 'Scheduled' : nameOf(m.to)}
          </Txt>
          {!open && `  ${previewText(dir, text)}`}
        </Txt>
      </Pressable>
      {open && <Markdown text={text} />}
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
  bubble: { borderRadius: 20, paddingHorizontal: 14, paddingVertical: 9 },
  faint: { opacity: 0.55 },
  held: { borderWidth: 1, borderStyle: 'dashed' },
  failed: { gap: 8, alignItems: 'flex-end' },
  beside: { flexDirection: 'row', alignItems: 'center', gap: 8, maxWidth: '92%' },
  resend: { flexDirection: 'row', gap: 8 },
  small: { flexDirection: 'row', alignItems: 'center', gap: 6, height: 34, borderRadius: 17, paddingHorizontal: 12 },
  answers: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  aside: { gap: 8 },
  output: { borderRadius: 10, padding: 12, alignSelf: 'stretch' },
  mono: { fontFamily: 'Menlo' },
});
