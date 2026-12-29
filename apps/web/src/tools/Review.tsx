// A Ready task's result and the founder's verdict on it: shared by a story's sub-task panel and a task's own page.
import { useKept } from '@handline/app-react';
import { useLost } from '#src/connection/lost.ts';
import type { CommentFile, TaskDetail } from '@handline/client';
import { useAttachmentUrl } from '@handline/app-data';
import { Check, Play } from 'lucide-react';
import { useState, type ReactNode, type KeyboardEvent } from 'react';
import { MessageImages, missingWord, PicturesViewer } from '#src/chat/MessageImages.tsx';
import { ChangeSize, TaskCode } from '#src/tools/TaskCode.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Markdown } from '#src/ui/Markdown.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';
import { playVideo } from '#src/viewer/VideoPlayer.tsx';
import { AgentNotes, SummaryLines } from '#src/tools/ReadySummary.tsx';
import { AskedWords, FreshEyes, LandedUnseen } from '#src/tools/ReadyWords.tsx';

/** A Ready task's result, in the order the founder judges it: his words of the request, the pictures or video, the fresh-eyes answer,
 *  the code, then what changed from the plan. */
export function Result({ t, review }: { t: TaskDetail; review: NonNullable<TaskDetail['review']> }) {
  const [open, setOpen] = useState<string | null>(null);
  const comment = t.comments.find((m) => m.id === review.comment);
  const files = comment?.files ?? [];
  const posters = new Set(files.map((f) => f.poster).filter(Boolean));
  const pictures = files.filter((f) => f.kind === 'image' && !posters.has(f.id));
  const videos = files.filter((f) => f.kind === 'video');
  const others = files.filter((f) => f.kind !== 'image' && f.kind !== 'video');
  return (
    <div className="flex flex-col gap-5 text-sm">
      {review.summary && <SummaryLines summary={review.summary} />}
      <AskedWords review={review} />
      {pictures.length + videos.length > 0 && (
        <div className="grid grid-cols-3 gap-3">
          {pictures.map((f) => (
            <PictureThumb key={f.id} f={f} onOpen={() => setOpen(f.id)} />
          ))}
          {videos.map((f) => (
            <Video key={f.id} f={f} />
          ))}
        </div>
      )}
      <PicturesViewer pictures={pictures.map((f) => ({ id: f.id, name: f.name }))} open={open} onClose={() => setOpen(null)} />
      {others.length > 0 && <MessageImages images={others.map((f) => ({ id: f.id, name: f.name, mime: f.mime, size: f.bytes }))} />}
      <FreshEyes review={review} />
      <details className="rounded-md border border-border">
        <summary className="flex cursor-pointer items-center gap-2 px-3 py-2 text-xs text-muted">
          Code <ChangeSize task={t.id} />
        </summary>
        <TaskCode task={t.id} />
      </details>
      {comment &&
        (review.summary ? (
          <AgentNotes who={comment.author}>
            <Markdown text={comment.text} author={comment.author} pictures={comment.files} />
          </AgentNotes>
        ) : (
          <div className="flex flex-col gap-1">
            <span className="text-xs text-muted">Changed from the plan</span>
            <Markdown text={comment.text} author={comment.author} pictures={comment.files} />
          </div>
        ))}
      {review.redo > 0 && <p className="text-xs text-muted">Sent back {review.redo === 1 ? 'once' : `${review.redo} times`}.</p>}
      {!review.ready &&
        (review.auto && t.state === 'done' ? <LandedUnseen t={t} /> : <p className="text-xs text-muted">{verdictLine(review)}</p>)}
    </div>
  );
}

/** What the newest verdict was: an OK the agent took from the founder's comment names that comment. */
function verdictLine(review: NonNullable<TaskDetail['review']>) {
  if (!review.ok) return 'Sent back';
  if (review.auto) return 'Approved without your look';
  return review.ok_from ? `Approved in your comment ${review.ok_from}` : 'Approved';
}

/** A picture of the result, cut to one height; a click opens it whole. */
export function PictureThumb({ f, onOpen }: { f: CommentFile; onOpen: () => void }) {
  const { url, failed, removed, gone } = useAttachmentUrl(f.id, { thumb: false });
  return (
    <figure className="flex min-w-0 flex-col gap-1">
      <button
        type="button"
        onClick={onOpen}
        title={f.name}
        className="overflow-hidden rounded-md border border-border bg-surface outline-none focus-visible:ring-2 focus-visible:ring-accent"
      >
        {url ? (
          <img src={url} alt={f.name} className="h-37 w-full object-cover object-top" />
        ) : (
          <span className="grid h-37 place-items-center text-xs text-muted">{missingWord({ failed, removed, gone })}</span>
        )}
      </button>
      <figcaption className="text-xs text-muted">{f.name.replace(/\.\w+$/, '')}</figcaption>
    </figure>
  );
}

function Video({ f }: { f: CommentFile }) {
  return (
    <figure className="flex flex-col gap-1">
      <button type="button" onClick={() => playVideo(f.id, f.name)} className="relative overflow-hidden rounded-md border border-border">
        {f.poster ? <Poster id={f.poster} /> : <div className="h-37 bg-hover/30" />}
        <span className="absolute inset-0 m-auto flex size-12 items-center justify-center rounded-full bg-fg/60 text-bg">
          <Play size={20} />
        </span>
      </button>
      <figcaption className="text-xs text-muted">{f.name}</figcaption>
    </figure>
  );
}

function Poster({ id }: { id: string }) {
  const url = useAttachmentUrl(id, { thumb: false }).url;
  return url ? <img src={url} alt="" className="h-37 w-full object-cover object-top opacity-80" /> : <div className="h-37 bg-hover/30" />;
}

type NoteOpts = { title: string; hint: string; go: string; required: boolean; initial?: string; icon?: ReactNode };

/** A note for an ask: resolves the text (maybe empty when not required), or undefined when cancelled. */
export function note(o: NoteOpts) {
  return openModal<string>((close) => <NoteWindow {...o} close={close} />);
}

/** Cmd-Enter (Ctrl-Enter) in the box sends, as the button does. */
function NoteWindow({ title, hint, go, required, initial = '', icon = <Check />, close }: NoteOpts & { close: (v?: string) => void }) {
  const [text, setText] = useKept('note', initial);
  const lost = useLost();
  const blocked = lost || (required && !text.trim());
  const send = () => !blocked && close(text.trim());
  const sendOnCmdEnter = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key !== 'Enter' || !(e.metaKey || e.ctrlKey) || e.nativeEvent.isComposing) return;
    e.preventDefault();
    send();
  };
  return (
    <ModalFrame
      title={title}
      footer={
        <>
          <Button onClick={() => close()}>Cancel</Button>
          <Button variant="primary" icon={icon} disabled={blocked} onClick={send}>
            {go}
          </Button>
        </>
      }
    >
      <textarea
        autoFocus
        rows={4}
        value={text}
        placeholder={hint}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={sendOnCmdEnter}
        className="w-full rounded-md border border-border bg-bg p-2 text-sm text-fg outline-none placeholder:text-muted focus:border-accent"
      />
    </ModalFrame>
  );
}
