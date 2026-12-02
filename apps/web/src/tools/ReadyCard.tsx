// A Ready as one card in Activity, under its ask: the request, the pictures, the check, the code and the verdict, by the reply box.
import type { TaskDetail } from '@handline/client';
import { useState } from 'react';
import { PicturesViewer } from '#src/chat/MessageImages.tsx';
import { PictureThumb } from '#src/tools/Review.tsx';
import { ChangesButton } from '#src/tools/TaskCode.tsx';
import { Verdict } from '#src/tools/Verdict.tsx';

/** `pictures` is false when the ask's row is the comment itself, which draws them. */
export function ReadyCard({ t, review, pictures }: { t: TaskDetail; review: NonNullable<TaskDetail['review']>; pictures: boolean }) {
  const [open, setOpen] = useState<string | null>(null);
  const files = pictures ? (t.comments.find((m) => m.id === review.comment)?.files ?? []) : [];
  const shown = files.filter((f) => f.kind === 'image');
  return (
    <div className="flex flex-col gap-3 rounded-lg border border-border px-4 py-3 text-sm">
      {review.request && <p className="text-fg">{review.request}</p>}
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
        <Verdict t={t} bare />
      </div>
    </div>
  );
}
