// A Ready as one card in Activity, under its ask: the pictures, the check, and the code, and the verdict at its foot (also in the title line).
import type { TaskDetail } from '@handline/client';
import { MonitorOff } from 'lucide-react';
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
      {shown.length > 0 && !review.no_screen && (
        <div className="grid grid-cols-4 gap-3">
          {shown.map((f) => (
            <PictureThumb key={f.id} f={f} onOpen={() => setOpen(f.id)} />
          ))}
        </div>
      )}
      <PicturesViewer pictures={shown.map((f) => ({ id: f.id, name: f.name }))} open={open} onClose={() => setOpen(null)} />
      {review.no_screen && (
        <p className="flex items-center gap-1.5 truncate text-muted" title={review.no_screen}>
          <MonitorOff size={14} className="shrink-0" aria-hidden />
          No screen change: {review.no_screen}
        </p>
      )}
      {review.fresh_eyes && !review.no_screen && (
        <p className="truncate text-muted" title={review.fresh_eyes}>
          Checked: {review.fresh_eyes}
        </p>
      )}
      <div className="flex flex-wrap items-center justify-end gap-2">
        <span className="mr-auto">
          <ChangesButton task={t.id} />
        </span>
        <Verdict t={t} bare approveLook="secondary" />
      </div>
    </div>
  );
}
