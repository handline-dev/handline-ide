// What a screen change's Ready keeps beside its pictures: the founder's own words of the request, and the fresh-eyes answer on them.
import type { TaskDetail } from '@handline/client';
import { withoutMarks } from '@handline/app-core/shared';
import { useWrite } from '@handline/app-data';
import { useLost } from '#src/connection/lost.ts';
import { Button } from '#src/ui/Button.tsx';
import { Markdown } from '#src/ui/Markdown.tsx';
import { sayRefusal } from '#src/ui/refusal.tsx';

type Review = NonNullable<TaskDetail['review']>;

/** The founder's words, first, so the pictures are judged against them. */
export function AskedWords({ review }: { review: Review }) {
  if (!review.request) return null;
  return (
    <blockquote className="border-l-2 border-accent pl-3 text-fg">
      {/* eslint-disable-next-line no-restricted-syntax -- Markdown writes the names */}
      <Markdown text={withoutMarks(review.request)} />
    </blockquote>
  );
}

/** The fresh-eyes answer, verbatim, under the pictures it was given. */
export function FreshEyes({ review }: { review: Review }) {
  if (!review.fresh_eyes) return null;
  return (
    <div className="flex flex-col gap-1">
      <span className="text-xs text-muted">Fresh eyes</span>
      <div className="text-muted">
        <Markdown text={review.fresh_eyes} />
      </div>
    </div>
  );
}

/** A fix that took the automatic OK: it landed without the founder's look, and Reopen sends it back. */
export function LandedUnseen({ t }: { t: TaskDetail }) {
  const reopen = useWrite('task.reopen', undefined, { sayRefused: sayRefusal });
  const lost = useLost();
  return (
    <span className="flex items-center justify-between gap-2 text-xs text-muted">
      Landed without your look
      <Button busy={reopen.isPending} disabled={lost} onClick={() => reopen.mutate({ task: t.id })}>
        Reopen
      </Button>
    </span>
  );
}
