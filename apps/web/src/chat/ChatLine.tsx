import { Ago } from '#src/ui/Ago.tsx';
import { answeredQuestion, drawsNothing } from '@handline/app-core/chat';
import { PlanCard } from '#src/chat/PlanCard.tsx';
import { AnsweredLine } from '#src/chat/AnsweredLine.tsx';
import { MacAnsweredLine } from '#src/chat/MacAskLine.tsx';
import { isPerson, maybeRanNote, sideOf, tickLevel, type TimelineEntry, clockTime } from '@handline/app-core/shared';
import type { TranscriptItem } from '@handline/client';
import { motion } from 'framer-motion';
import { CircleAlert, CornerDownRight } from 'lucide-react';
import { BangCard } from '#src/chat/BangCard.tsx';
import { AgentNote } from '#src/chat/AgentNote.tsx';
import { CompactionLine } from '#src/chat/CompactionLine.tsx';
import { MoveLine } from '#src/chat/agent/AccountSwitch.tsx';
import { StoppedLine } from '#src/chat/agent/StoppedLine.tsx';
import { ToolMoveLine } from '#src/chat/agent/ToolMoveLine.tsx';
import { Actions, CopyButton } from '#src/chat/MessageActions.tsx';
import { useReadingOf } from '#src/chat/voice/Listen.tsx';
import { MessageImages } from '#src/chat/MessageImages.tsx';
import { SentComments } from '#src/chat/SentComments.tsx';
import { readSentComments } from '#src/changes/sentComments.ts';
import { NotSent } from '#src/chat/NotSent.tsx';
import { Ticks } from '#src/chat/Ticks.tsx';
import { HeldLine } from '#src/chat/HeldLine.tsx';
import { Markdown } from '#src/ui/Markdown.tsx';
import { Quotable } from '#src/ui/Quotable.tsx';
import { usePreview } from '#src/ui/refs.tsx';
import { fade as fadeIn } from '#src/motion.ts';
import { CommandsOf } from '#src/chat/CommandBlock.tsx';

/** One line of the chat: a compaction, or a message or reply (its pictures above its text) with copy and quote on hover. A line with neither draws nothing.
 * It fades in when it arrives; lines already there when the chat opens just show (`fade` off). */
/** What a message is sent in reply to: a message (its parent) or one of the agent's replies (parent_item), with the words picked from it. */
export type Reply = { kind: 'message' | 'item'; id: number; text: string; quote?: string };

/** The longest quote chat.send takes (the daemon's quoteMax, in characters). */
const QUOTE_MAX = 1000;
const flat = (s: string) => s.replace(/\s+/g, ' ').trim();
/** A chat quote is words that are in the text, and no more than the daemon takes. */
const inText = (text: string, picked: string) => [...flat(picked)].length <= QUOTE_MAX && flat(text).includes(flat(picked));

/** The n of the block chat.send starts a person's `!` message as: `<message id>:1000`. */
const BANG_BLOCK = 1000;

const outputOf = (b: TranscriptItem) => [b.stdout, b.stderr].filter(Boolean).join('\n') || undefined;

export function ChatLine({
  e,
  agent,
  me,
  onReply,
  bash,
  moveNote,
  fade: fades = true,
}: {
  e: TimelineEntry;
  agent: string;
  me: string;
  /** Left out where there is no box to write in: the line then offers Copy alone. */
  onReply?: (r: Reply) => void;
  /** What this ! line ran and printed, once the daemon has paired them. */
  bash?: TranscriptItem;
  /** For a Moved to line: the handoff note of the session the move started. */
  moveNote?: string | null;
  fade?: boolean;
}) {
  const key = `${e.kind}:${e.id}`;
  const { speaking: spoken } = useReadingOf(key);
  if (drawsNothing(e)) return null;
  const fade = { initial: fades ? { opacity: 0 } : (false as const), animate: { opacity: 1 }, transition: fadeIn };
  if (e.kind === 'item' && e.item.steps?.length)
    return (
      <motion.div data-id={key} {...fade}>
        <PlanCard item={e.item} />
      </motion.div>
    );
  if (e.kind === 'item' && e.item.session)
    return (
      <motion.div data-id={key} {...fade}>
        <CompactionLine at={e.at} {...e.item.session} />
      </motion.div>
    );
  // A move that did not run is the bar over the message box, not a line here.
  if (e.kind === 'item' && e.item.move_failed && !e.item.account_moved) return null;
  if (e.kind === 'item' && e.item.stopped)
    return (
      <motion.div data-id={key} {...fade}>
        <StoppedLine agent={agent} stopped={e.item.stopped} />
      </motion.div>
    );
  if (e.kind === 'item' && e.item.account_moved)
    return (
      <motion.div data-id={key} {...fade}>
        <MoveLine at={e.at} moved={e.item.account_moved} note={moveNote} />
      </motion.div>
    );
  if (e.kind === 'item' && e.item.tool_moved)
    return (
      <motion.div data-id={key} {...fade}>
        <ToolMoveLine at={e.at} moved={e.item.tool_moved} />
      </motion.div>
    );
  if (e.kind === 'item' && e.item.macos_answered)
    return (
      <motion.div data-id={key} {...fade}>
        <MacAnsweredLine at={e.at} answered={e.item.macos_answered} />
      </motion.div>
    );
  if (e.kind === 'item' && answeredQuestion(e.item))
    return (
      <motion.div data-id={key} {...fade}>
        <AnsweredLine i={e.item} arrived={fades} />
      </motion.div>
    );
  // A command with no message to fold into: typed at the terminal, or sent before messages recorded their landing.
  if (e.kind === 'item' && e.item.kind === 'bash') {
    const command = e.item.command ?? '';
    return (
      <motion.div data-id={key} {...fade} className="group flex flex-col items-start">
        <BangCard command={command} output={outputOf(e.item)} dropped={e.item.dropped_lines} />
        <div className="mb-2 flex h-6 items-center gap-1.5 text-xs text-muted opacity-0 transition-opacity group-hover:opacity-100 focus-within:opacity-100">
          <time dateTime={e.at} title={clockTime(e.at)}>
            <Ago at={e.at} />
          </time>
          <CopyButton text={command} />
        </div>
      </motion.div>
    );
  }
  // A message that does not involve the founder is the agent's talk with another: a quiet line, read whole on a click. What it said to
  // others and a message typed at it on a schedule; the daemon lists no other (a task between agents is its task card).
  if (e.kind === 'message' && !isPerson(e.message.from, me) && !isPerson(e.message.to, me)) {
    return (
      <motion.div data-id={key} {...fade} className="flex">
        <AgentNote m={e.message} />
      </motion.div>
    );
  }
  // A message with pictures reads from its parts: the text with each picture's reference left out, the pictures drawn above it.
  const parts = e.kind === 'message' ? e.message.parts : undefined;
  const text =
    e.kind === 'item'
      ? (e.item.text ?? '')
      : e.kind === 'proposal'
        ? ''
        : parts
          ? parts
              .flatMap((p) => ('text' in p ? [p.text] : []))
              .join('')
              .trim()
          : e.message.body;
  const images = e.kind === 'message' ? (e.message.attachments ?? []).map(({ bytes, ...a }) => ({ ...a, size: bytes })) : [];
  if (!text && !images.length) return null;
  const mine = e.kind === 'message' && sideOf(e.message, agent, me) === 'person';
  const bang = !!bash || (mine && text.startsWith('!'));
  const reply = (quote?: string) =>
    e.kind === 'item' || e.kind === 'message'
      ? onReply?.({ kind: e.kind, id: e.kind === 'item' ? e.item.id : e.message.id, text, quote })
      : undefined;
  const m = e.kind === 'message' ? e.message : null;
  const failed = mine && m?.state === 'failed';
  // Mine, not yet with the agent (behind an open prompt or a running turn): a dashed bubble that turns solid in place when it goes.
  const held = mine && !!m && !failed && tickLevel(m).held;
  const level = m ? tickLevel(m).level : 2;
  const onHover = 'transition-opacity group-hover:opacity-100 group-focus-within/foot:opacity-100';
  const side = mine && !bang ? 'items-end' : 'items-start';
  const sentComments = mine ? readSentComments(text) : null;
  // Its command fences run in the agent's terminal: an agent's reply item, or a message in this chat.
  const commands =
    e.kind === 'item' && e.item.kind === 'reply'
      ? { agent, owner: `r${e.item.id}`, runs: e.item.runs }
      : m
        ? { agent, owner: String(m.id), runs: m.runs }
        : null;
  return (
    // The hover row keeps its height when hidden: that row is the space between lines. Mine sit on the right, on the selection colour.
    // data-failed: the desktop shell's look for a send under way (update.ts) leaves a failed one out.
    <motion.div data-id={key} data-failed={m?.state === 'failed' || undefined} {...fade} className={`group flex flex-col ${side}`}>
      <div className={failed ? `flex max-w-full min-w-0 items-center gap-2 ${bang ? 'w-full' : ''}` : 'contents'}>
        {failed && <CircleAlert size={18} aria-hidden className="shrink-0 text-danger" />}
        <div className={failed ? `flex min-w-0 flex-col opacity-60 ${side} ${bang ? 'flex-1' : ''}` : 'contents'}>
          <MessageImages images={images} end={mine && !bang} />
          {m?.parent != null && <Reference text={m.parent_text} onClick={() => jumpTo(m.parent!)} />}
          {m?.parent_item && <Reference text={m.parent_item.text} />}
          {text && (
            <Quotable on={!mine && !!onReply} accept={(p) => inText(text, p)} onQuote={(p) => reply(flat(p))}>
              {bang ? (
                <BangCard
                  command={bash?.command ?? text.slice(1).trim()}
                  run={m?.runs?.find((r) => r.block === `${m.id}:${BANG_BLOCK}`)}
                  output={bash && outputOf(bash)}
                  dropped={bash?.dropped_lines}
                />
              ) : (
                <div
                  className={`max-w-150 min-w-0 text-base text-fg ${images.length ? 'mt-2' : ''} ${mine ? `rounded-xl border px-4 py-2 transition-colors ${held ? 'border-dashed border-muted' : 'border-transparent bg-selected'}` : ''}`}
                >
                  {sentComments ? (
                    <SentComments agent={agent} {...sentComments} />
                  ) : (
                    <CommandsOf.Provider value={commands}>
                      <Markdown
                        text={text}
                        author={mine ? undefined : agent}
                        pictures={e.kind === 'item' ? e.item.attachments : undefined}
                      />
                    </CommandsOf.Provider>
                  )}
                </div>
              )}
            </Quotable>
          )}
        </div>
      </div>
      {mine && m?.receipt?.state === 'unknown' && (
        <p role="note" className="mt-1 max-w-150 text-xs text-danger">
          {maybeRanNote(text)}
        </p>
      )}
      {failed ? (
        <NotSent agent={agent} id={m.id} reason={m.sending_reason} />
      ) : held ? (
        <HeldLine agent={agent} id={m.id} at={e.at} left={bang} />
      ) : (
        // On hover: the agent's [buttons] time; mine: time, [buttons], and at the bubble's edge its ticks, which stay until both are lit.
        <div className="group/foot flex h-6 items-center gap-1.5 text-xs text-muted">
          <span className={`flex items-center gap-1.5 ${onHover} ${spoken ? 'opacity-100' : 'opacity-0'}`}>
            {mine ? (
              <>
                <time dateTime={e.at} title={clockTime(e.at)}>
                  <Ago at={e.at} />
                </time>
                {onReply ? <Actions text={text} onQuote={() => reply()} /> : <CopyButton text={text} />}
              </>
            ) : (
              <>
                {onReply ? <Actions text={text} onQuote={() => reply()} listen={{ id: key, who: agent }} /> : <CopyButton text={text} />}
                <time dateTime={e.at} title={clockTime(e.at)}>
                  <Ago at={e.at} />
                </time>
              </>
            )}
          </span>
          {mine && m && (
            <span className={`flex ${bang ? 'order-first' : ''} ${level < 2 ? '' : `${onHover} opacity-0`}`}>
              <Ticks level={level} />
            </span>
          )}
        </div>
      )}
    </motion.div>
  );
}

/** Above a reply, what it answers: one line of the message's words; a click goes to that message when it is loaded. */
export function Reference({ text, onClick }: { text?: string; onClick?: () => void }) {
  const preview = usePreview();
  return (
    <button
      type="button"
      disabled={!onClick}
      onClick={onClick}
      className="mb-1 flex max-w-80 min-w-0 items-center gap-1 rounded-md px-1 text-left text-xs text-muted enabled:hover:bg-hover/30"
    >
      <CornerDownRight size={12} className="shrink-0" />
      <span className="min-w-0 truncate">{preview(text) || 'An earlier message'}</span>
    </button>
  );
}

/** Scrolls the message with this id into the middle of the chat, when it is drawn. */
function jumpTo(id: number) {
  document.querySelector(`[data-id="message:${id}"]`)?.scrollIntoView({ block: 'center', behavior: 'smooth' });
}
