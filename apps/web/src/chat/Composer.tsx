import { markStarts } from '@handline/app-core/shared';
import { useSuggest, type Command } from '#src/chat/Suggest.tsx';
import { DropHint, DropOver } from '#src/ui/fileDrop.tsx';
import { AnimatePresence } from 'framer-motion';
import { Grow } from '#src/ui/Grow.tsx';
import { ArrowUp, CornerDownLeft, Paperclip, Square, SquareTerminal, type LucideIcon } from 'lucide-react';
import {
  useContext,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
  type SubmitEvent,
  type ClipboardEvent,
  type ChangeEvent,
  type KeyboardEvent,
} from 'react';
import { ImageViewer, type MarkedPicture } from '#src/viewer/ImageViewer.tsx';
import { MarkedChip, useBakeMarked } from '#src/chat/marked.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { FolderChip, tellTooMany, UploadChip, type Attachments } from '#src/chat/attachments.tsx';
import { readDropped } from '#src/ui/fileDrop.tsx';
import { takesFocus } from '#src/chat/focusAsked.ts';
import { useFitHeight } from '#src/ui/useFitHeight.ts';
import { useHoldToTalk } from '#src/chat/voice/HoldToTalk.tsx';
import { keptState, useNameOf, useTagOf } from '@handline/app-data';
import { useShortcut, useShortcutButton, type ShortcutId } from '#src/ui/shortcut.ts';
import { WINDOW } from '#src/ui/windows.ts';

const useBaking = keptState(() => ({ on: false }));

/** The box a message is written in: grows to a cap, Enter sends, Shift+Enter breaks a line; attach and `leading` left, `trailing` and
 *  send right. While the agent works with nothing written, send is Stop (Esc too). A leading `!` is bash mode (orange border, Bash
 *  chip, mono text): the text runs in the agent's terminal; Esc, or Backspace on empty, goes back. */
export function Composer({
  agent,
  draft,
  setDraft,
  attach,
  onSend,
  leading,
  trailing,
  running = false,
  onStop,
  locked,
  above,
  placeholder,
  commands = [],
  mentionFirst,
  mentionPeople,
  sendLabel,
  onEmpty,
  focusOn,
}: {
  agent: string;
  draft: string;
  setDraft: (next: string | ((d: string) => string)) => void;
  attach: Attachments;
  /** `task`: the message opens a task for the agent, its first line the title. */
  onSend: (body: string, attachments: string[], task?: { title: string }) => void;
  leading?: ReactNode;
  trailing?: ReactNode;
  running?: boolean;
  onStop?: () => void;
  /** Enter and the send button wait while it is set (a task's give-back under way); the box stays open to write in. */
  locked?: boolean;
  /** A row at the top of the box (what the message replies to); the box takes focus when it comes. */
  above?: ReactNode;
  /** The box's hint when empty; `Message <agent>` by default. */
  placeholder?: string;
  /** What `/` offers at the start of the line; `@` offers the agents always. */
  commands?: Command[];
  /** Agents the @ list offers first, in this order. */
  mentionFirst?: string[];
  /** The @ list offers the other people too. */
  mentionPeople?: boolean;
  /** A word on the send button beside its arrow (Answer while the box answers the founder's turn). */
  sendLabel?: string;
  /** Send with nothing written or going up runs this, with its label on the button, instead of staying disabled. */
  onEmpty?: { label: string; icon: LucideIcon; run: (button: HTMLElement) => void; shortcut?: ShortcutId };
  /** The box takes the focus each time this changes to something: a reply picked. */
  focusOn?: unknown;
}) {
  const dropOver = useContext(DropOver);
  const [viewing, setViewing] = useState<number | null>(null);
  const shown = attach.uploads.filter((d) => d.preview);
  const marked = attach.marked.list;
  const starts = markStarts(marked.map((d) => d.marks));
  const bakeMarked = useBakeMarked();
  const baking = useBaking(agent);
  const box = useRef<HTMLTextAreaElement>(null);
  const send = useRef<HTMLButtonElement>(null);
  // Height follows the text, and the box's width; the cap is max-h-60.
  useFitHeight(box, draft);
  useEffect(() => {
    const el = box.current;
    if (!focusOn || !el) return;
    el.focus();
    el.setSelectionRange(el.value.length, el.value.length);
  }, [focusOn]);
  useEffect(() => (box.current ? takesFocus(agent, box.current) : undefined), [agent]);
  const talk = useHoldToTalk({ box, draft, setDraft });
  const suggest = useSuggest({ draft, setDraft, commands, first: mentionFirst, people: mentionPeople, home: agent });
  const tag = useTagOf()(agent);
  const name = useNameOf()(agent);
  const word = tag === name ? tag : `helper ${tag}`;
  // A command keeps its `!` in the draft, first, whatever came before it; the box shows it as the chip.
  const bash = draft.startsWith('!');
  const write = (v: string) => setDraft(/^\s+!/.test(v) ? v.trimStart() : v);
  // Typing the `!` in front of words already written hides it: the caret stays where it was, one back.
  const caret = useRef<number | null>(null);
  useLayoutEffect(() => {
    if (caret.current === null) return;
    box.current?.setSelectionRange(caret.current, caret.current);
    caret.current = null;
  }, [bash]);
  const body = draft.trim();
  // A message goes once every image in it is up and nothing is held back; one with images may go without text. A command needs text only.
  const canSend = !locked && !baking.state.on;
  const hasMessage = Boolean(body || attach.ids.length || marked.length);
  const ready = canSend && (bash ? !!body.slice(1).trim() : hasMessage && attach.sendable);
  const empty = canSend && !bash && !hasMessage && attach.sendable ? onEmpty : undefined;
  const label = bash ? undefined : (empty?.label ?? sendLabel);
  const emptyKey = useShortcutButton(empty?.shortcut, { disabled: !empty });
  // R from anywhere in its window goes into the box, and Esc leaves it for the window, whose letter keys then act.
  useShortcut('task.reply', () => box.current?.focus(), {
    when: () => !!box.current?.closest(`[${WINDOW}]`)?.contains(document.activeElement),
  });
  const submit = () => {
    if (baking.get().on || suggest.command(draft)) return;
    if (empty) return send.current && empty.run(send.current);
    if (!ready) return;
    // A command goes alone: what is attached stays in the box for the next message.
    if (bash) {
      onSend(body, []);
      setDraft('');
      return;
    }
    if (attach.over) return tellTooMany();
    if (!marked.length) {
      onSend(body, attach.ids);
      setDraft('');
      attach.clear();
      return;
    }
    // Take this message out while the marks are drawn, so new drafts can stay in the box.
    const pending = { attachments: attach.ids, ...attach.takeOut() };
    baking.set({ on: true });
    setDraft('');
    bakeMarked(body, marked).then(
      ({ text, ids }) => {
        onSend(text.trim(), [...ids, ...pending.attachments]);
        pending.gone();
        baking.set({ on: false });
      },
      (e: unknown) => {
        pending.back();
        setDraft((since) => [draft, since].filter(Boolean).join('\n'));
        baking.set({ on: false });
        toastFailed('The marked pictures did not go', e);
      },
    );
  };
  // The viewer's pictures in the order their numbers run: the marked ones with their marks to change, then those going up, which
  // join the end once marked.
  const viewed = [...marked.map((d) => ({ url: d.url, name: d.name })), ...shown.map((d) => ({ url: d.preview, name: d.name }))];
  const takeViewed = (out: MarkedPicture[]) => {
    const changes = new Map(out.filter((m) => m.index < marked.length).map((m) => [marked[m.index].key, m.marks]));
    const fresh = out.filter((m) => m.index >= marked.length && m.marks.length);
    for (const m of fresh) attach.remove(shown[m.index - marked.length].key);
    attach.marked.remark(changes);
    if (fresh.length) attach.marked.add(fresh);
    box.current?.focus();
  };
  const submitDraft = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    submit();
  };
  const pasteFiles = (e: ClipboardEvent<HTMLTextAreaElement>) => {
    if (!e.clipboardData.files.length) return;
    e.preventDefault();
    void readDropped(e.clipboardData).then((dropped) => attach.add(dropped, box.current));
  };
  const writeDraft = (e: ChangeEvent<HTMLTextAreaElement>) => {
    const v = e.target.value;
    if (!bash && v.trimStart().startsWith('!'))
      caret.current = Math.max(0, e.target.selectionStart - 1 - (v.length - v.trimStart().length));
    write(bash ? `!${v}` : v);
  };
  const handleComposerKey = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (!bash && (talk.onKeyDown(e) || suggest.onKeyDown(e))) return;
    if (bash && (e.key === 'Escape' || (e.key === 'Backspace' && draft === '!'))) {
      e.preventDefault();
      setDraft(draft.slice(1));
      return;
    }
    if (e.key === 'Escape' && running && onStop) {
      e.preventDefault();
      onStop();
      return;
    }
    if (e.key === 'Escape') {
      box.current?.closest<HTMLElement>(`[${WINDOW}]`)?.focus();
      return;
    }
    if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      // An empty box has nothing to send: its button's own action is a press or its letter.
      if (!e.repeat && !empty) submit();
    }
  };
  return (
    <form
      className={`relative my-3 flex flex-col gap-2 rounded-xl border bg-bg py-2 pr-2 pl-4 ${bash ? 'border-warning' : talk.holding ? 'border-danger' : 'border-border focus-within:border-accent'} ${dropOver ? 'ring-2 ring-accent' : ''}`}
      onSubmit={submitDraft}
    >
      <DropHint shown={dropOver} />
      {!bash && suggest.menu}
      {/* Held to the box's width: a long line in it truncates instead of widening the page. */}
      <AboveSlot>{above}</AboveSlot>
      {attach.uploads.length + attach.folders.length + marked.length > 0 && (
        <div className="flex flex-wrap gap-2 pt-1">
          {marked.map((d, i) => (
            <MarkedChip
              key={`m${d.key}`}
              draft={d}
              from={starts[i]}
              onOpen={() => setViewing(i)}
              onRemove={() => attach.marked.remove(d.key)}
            />
          ))}
          {attach.uploads.map((d) => (
            <UploadChip
              key={`u${d.key}`}
              draft={d}
              onOpen={d.preview ? () => setViewing(marked.length + shown.indexOf(d)) : undefined}
              onRemove={() => attach.remove(d.key)}
              onRetry={() => attach.retry(d.key)}
            />
          ))}
          {viewing !== null && (
            <ImageViewer
              pictures={viewed}
              start={viewing}
              onClose={() => setViewing(null)}
              seed={marked.map((d) => d.marks)}
              pen
              onMarked={takeViewed}
            />
          )}
          {attach.folders.map((d) => (
            <FolderChip key={`f${d.key}`} draft={d} onRemove={() => attach.removeFolder(d.key)} onRetry={() => attach.retryFolder(d.key)} />
          ))}
        </div>
      )}
      {suggest.refused && <p className="text-xs text-muted">{suggest.refused}</p>}
      <div className="flex items-start gap-2">
        {bash && <BashChip className="mt-0.5" />}
        <textarea
          onPaste={pasteFiles}
          ref={box}
          value={bash ? draft.slice(1) : draft}
          onChange={writeDraft}
          onKeyDown={handleComposerKey}
          onKeyUp={talk.onKeyUp}
          rows={1}
          placeholder={bash ? `A command for ${word}'s terminal` : (placeholder ?? `Message ${word}`)}
          className={`scrollbar-auto max-h-60 min-h-7 flex-1 resize-none bg-transparent py-0.5 pr-2 text-fg outline-none placeholder:text-muted ${bash ? 'font-mono text-sm' : 'text-base'}`}
        />
      </div>
      <div className="-ml-2 flex items-center gap-1">
        {!talk.holding && <AttachButton onPick={(dropped) => attach.add(dropped, box.current)} />}
        {!talk.holding && leading}
        <span className="flex-1 truncate px-1 text-xs text-muted">{bash && 'Esc for a message'}</span>
        {!talk.holding && trailing}
        {!bash && talk.mic}
        {running && onStop && !ready ? (
          <button
            type="button"
            aria-label="Stop"
            title="Stop (Esc)"
            onClick={onStop}
            className="grid size-7 shrink-0 place-items-center rounded-md bg-fg text-bg transition-opacity outline-none hover:opacity-80 focus-visible:ring-2 focus-visible:ring-accent"
          >
            <Square size={12} fill="currentColor" />
          </button>
        ) : (
          <button
            ref={send}
            {...emptyKey}
            type="submit"
            aria-label={bash ? 'Run' : (label ?? 'Send')}
            title={bash ? 'Run (Enter)' : (emptyKey.title ?? label ?? 'Send')}
            disabled={!ready && !empty}
            className={`flex h-7 shrink-0 items-center justify-center gap-1 rounded-md outline-none focus-visible:ring-2 focus-visible:ring-accent disabled:bg-hover disabled:text-muted ${label ? 'px-2.5 text-sm font-medium' : 'w-7'} ${bash ? 'bg-warning text-bg' : empty ? 'border border-border text-fg hover:bg-hover/30' : 'bg-accent text-accent-fg'}`}
          >
            {bash ? <CornerDownLeft size={15} /> : empty ? <empty.icon size={14} /> : <ArrowUp size={16} />}
            {label}
          </button>
        )}
      </div>
    </form>
  );
}

/** The mark of a command run in the agent's terminal: in the box while one is written, and on the line it leaves in the chat. */
function BashChip({ className = '' }: { className?: string }) {
  return (
    <span className={`flex h-6 shrink-0 items-center gap-1 rounded-md bg-hover/40 px-1.5 text-xs font-medium text-fg ${className}`}>
      <SquareTerminal size={13} />
      Bash
    </span>
  );
}

/** The paperclip: picks files from disk to go with the message. */
function AttachButton({ onPick }: { onPick: Attachments['add'] }) {
  const picker = useRef<HTMLInputElement>(null);
  const picked = (e: ChangeEvent<HTMLInputElement>) => {
    const files = [...(e.target.files ?? [])];
    e.target.value = '';
    onPick(files.map((file) => ({ kind: 'file', name: file.name, files: [{ path: file.name, file }] })));
  };
  return (
    <>
      <button
        type="button"
        aria-label="Attach files"
        title="Attach files"
        onClick={() => picker.current?.click()}
        className="grid size-7 shrink-0 place-items-center rounded-md text-muted outline-none hover:bg-hover/30 hover:text-fg focus-visible:ring-2 focus-visible:ring-accent"
      >
        <Paperclip size={15} />
      </button>
      <input ref={picker} type="file" multiple hidden onChange={picked} />
    </>
  );
}

/** The strip over the message box: grows in when it arrives and out when it goes, so the chat moves with it. A node that draws
 *  nothing (a falsy child) leaves no slot. Held to the box's width: a long line in it truncates instead of widening the page. */
function AboveSlot({ children }: { children: ReactNode }) {
  return (
    <AnimatePresence initial={false}>
      {children && (
        <Grow key="above" className="min-w-0 overflow-hidden">
          {children}
        </Grow>
      )}
    </AnimatePresence>
  );
}
