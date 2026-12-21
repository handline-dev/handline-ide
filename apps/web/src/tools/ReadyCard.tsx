// A Ready as one card in Activity, under its ask: the pictures, the check, and the code, and the verdict at its foot (also in the title line).
import type { TaskDetail } from '@handline/client';
import { useState } from 'react';
import { PicturesViewer } from '#src/chat/MessageImages.tsx';
import { PictureThumb } from '#src/tools/Review.tsx';
import { ChangesButton } from '#src/tools/TaskCode.tsx';
import type { BoxNote } from '#src/tools/boxNote.ts';
import { Verdict } from '#src/tools/Verdict.tsx';
import { openSendBack } from '@handline/app-data';

/** `pictures` is false when the ask's row is the comment itself, which draws them. */
export function ReadyCard({
  t,
  review,
  pictures,
  boxNote,
}: {
  t: TaskDetail;
  review: NonNullable<TaskDetail['review']>;
  pictures: boolean;
  boxNote: BoxNote | null;
}) {
  const [open, setOpen] = useState<string | null>(null);
  const files = pictures ? (t.comments.find((m) => m.id === review.comment)?.files ?? []) : [];
  const shown = files.filter((f) => f.kind === 'image');
  return (
    <div className="flex flex-col gap-3 rounded-lg border border-border px-4 py-3 text-sm">
      {shown.length > 0 && (
        <div className="grid grid-cols-4 gap-3">
          {shown.map((f) => (
            <PictureThumb key={f.id} f={f} onOpen={() => setOpen(f.id)} />
          ))}
        </div>
      )}
      <PicturesViewer pictures={shown.map((f) => ({ id: f.id, name: f.name }))} open={open} onClose={() => setOpen(null)} />
      {review.fresh_eyes && (
        <p className="truncate text-muted" title={review.fresh_eyes}>
          Checked: {review.fresh_eyes}
        </p>
      )}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <ChangesButton task={t.id} />
        <Verdict t={t} bare onSendBack={() => openSendBack(t.id)} approveLook="secondary" boxNote={boxNote} />
      </div>
    </div>
  );
}
