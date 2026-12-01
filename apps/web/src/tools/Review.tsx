// A Ready task's result and the founder's verdict on it: shared by a story's sub-task panel and a task's own page.
import { lineCommentsText, redoLabel } from '@handline/app-core';
import type { CommentFile, TaskDetail } from '@handline/client';
import { useAttachmentUrl, useWrite } from '@handline/app-data';
import { Check, Play } from 'lucide-react';
import { useState } from 'react';
import { MessageImages, missingWord, PicturesViewer } from '#src/chat/MessageImages.tsx';
import { taskPlace, useLineDrafts } from '#src/changes/lineDrafts.ts';
import { ChangeSize, TaskCode } from '#src/tools/TaskCode.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Markdown } from '#src/ui/Markdown.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';
import { sayRefusal } from '#src/ui/refusal.tsx';
import { playVideo } from '#src/viewer/VideoPlayer.tsx';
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
      <AskedWords review={review} />
      <div className="grid grid-cols-3 gap-3">
        {pictures.map((f) => (
          <PictureThumb key={f.id} f={f} onOpen={() => setOpen(f.id)} />
        ))}
        {videos.map((f) => (
          <Video key={f.id} f={f} />
        ))}
      </div>
      <PicturesViewer pictures={pictures.map((f) => ({ id: f.id, name: f.name }))} open={open} onClose={() => setOpen(null)} />
      <MessageImages images={others.map((f) => ({ id: f.id, name: f.name, mime: f.mime, size: f.bytes }))} />
      <FreshEyes review={review} />
      <details className="rounded-md border border-border">
        <summary className="flex cursor-pointer items-center gap-2 px-3 py-2 text-xs text-muted">
          Code <ChangeSize task={t.id} />
        </summary>
        <TaskCode task={t.id} />
      </details>
      {comment && (
        <div className="flex flex-col gap-1">
          <span className="text-xs text-muted">Changed from the plan</span>
          <Markdown text={comment.text} />
        </div>
      )}
      {review.redo > 0 && <p className="text-xs text-muted">Sent back {review.redo === 1 ? 'once' : `${review.redo} times`}.</p>}
      {!review.ready && (review.auto ? <LandedUnseen t={t} /> : <p className="text-xs text-muted">{verdictLine(review)}</p>)}
    </div>
  );
}

/** What the newest verdict was: an OK the agent took from the founder's comment names that comment. */
function verdictLine(review: NonNullable<TaskDetail['review']>) {
  if (!review.ok) return 'Sent back; being worked again.';
  return review.ok_from ? `OK, merge (from your comment ${review.ok_from})` : 'OK given; merging.';
}

/** A picture of the result, cut to one height; a click opens it whole. */
function PictureThumb({ f, onOpen }: { f: CommentFile; onOpen: () => void }) {
  const { url, failed, removed, gone } = useAttachmentUrl(f.id, false);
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
  const url = useAttachmentUrl(id, false).url;
  return url ? <img src={url} alt="" className="h-37 w-full object-cover object-top opacity-80" /> : <div className="h-37 bg-hover/30" />;
}

/** Redo with a note, or OK: a Ready task's verdict. While line comments on its code wait as drafts, a second Redo sends it back with
 * them as its note (the whole text, which a Redo types to the agent), after asking for any words to add: a Redo raises the agent's review
 * level and has it keep a lesson, so it is never what sending comments does by itself. */
export function VerdictButtons({ t }: { t: TaskDetail }) {
  const ok = useWrite('task.ok');
  const redo = useWrite('task.redo');
  const drafts = useLineDrafts(taskPlace(t.id));
  const n = drafts.list.length;
  return (
    <span className="flex flex-wrap justify-end gap-2">
      {n > 0 && (
        <Button
          disabled={redo.isPending}
          onClick={() =>
            void note({ title: redoLabel(n), hint: 'Anything to add (optional)', go: 'Send back', required: false }).then((lead) => {
              if (lead === undefined) return;
              const sent = drafts.now();
              // The drafts are dropped on the call's own promise, not in a callback given with the call: a Redo that goes through
              // takes these buttons off the screen, and such a callback is not run once they are gone.
              void redo
                .mutateAsync({ task: t.id, note: lineCommentsText(sent, { lead }) })
                .then(() => drafts.drop(sent.map((c) => c.id)), sayRefusal);
            })
          }
        >
          {redoLabel(n)}
        </Button>
      )}
      <Button
        disabled={redo.isPending}
        onClick={() =>
          void note({ title: 'Redo', hint: 'What to change', go: 'Send back', required: true }).then(
            (n) => n && redo.mutate({ task: t.id, note: n }, { onError: sayRefusal }),
          )
        }
      >
        Redo
      </Button>
      <Button variant="primary" icon={<Check />} disabled={ok.isPending} onClick={() => ok.mutate({ task: t.id }, { onError: sayRefusal })}>
        OK
      </Button>
    </span>
  );
}

/** A note for an ask: resolves the text (maybe empty when not required), or undefined when cancelled. */
export function note({ title, hint, go, required }: { title: string; hint: string; go: string; required: boolean }) {
  return openModal<string>((close) => <NoteWindow title={title} hint={hint} go={go} required={required} close={close} />);
}

function NoteWindow({
  title,
  hint,
  go,
  required,
  close,
}: {
  title: string;
  hint: string;
  go: string;
  required: boolean;
  close: (v?: string) => void;
}) {
  const [text, setText] = useState('');
  return (
    <ModalFrame
      title={title}
      onClose={() => close()}
      footer={
        <>
          <Button onClick={() => close()}>Cancel</Button>
          <Button variant="primary" icon={<Check />} disabled={required && !text.trim()} onClick={() => close(text.trim())}>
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
        className="w-full rounded-md border border-border bg-bg p-2 text-sm text-fg outline-none placeholder:text-muted focus:border-accent"
      />
    </ModalFrame>
  );
}
