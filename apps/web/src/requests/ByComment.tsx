// A proposal an agent applied by naming the founder's comment: "By your comment" and the comment's first words, which open its task
// scrolled to it.
import type { MouseEvent } from 'react';
import type { Proposal } from '@handline/client';
import { useTask } from '@handline/app-data';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { openAtAsk, showComment } from '#src/tools/TaskTurn.ts';
import { usePreview } from '#src/ui/refs.tsx';

const WORDS = 6;
const stop = (e: MouseEvent) => e.stopPropagation();

const firstWords = (text: string) => {
  const words = text.split(/\s+/).filter(Boolean);
  return words.length > WORDS ? `${words.slice(0, WORDS).join(' ')}…` : words.join(' ');
};

/** Its words as a link; a row that is itself a button holds it, so it is a span with the link's role and keys, never a nested button. */
export function ByComment({ p }: { p: Proposal & { comment: number } }) {
  const task = p.task ?? 0;
  const said = useTask(task, { enabled: task > 0 }).data?.comments.find((c) => c.id === p.comment)?.text;
  const preview = usePreview();
  // A tab already open takes no mark as it opens: the comment is brought into view in it too.
  const open = useOpenable(task > 0 ? taskOf(task) : null, {
    onOpen: () => {
      openAtAsk(task, p.comment);
      setTimeout(() => showComment(p.comment, 'instant'));
    },
  });
  const words = said ? `“${firstWords(preview(said))}”` : null;
  return (
    <span className="min-w-0 truncate text-muted">
      By your comment
      {words && task > 0 && (
        <>
          {' '}
          {/* The row it sits in opens something else on the same press. */}
          <span onClick={stop} onAuxClick={stop}>
            <span role="link" tabIndex={0} {...open} className="cursor-pointer text-accent hover:underline">
              {words}
            </span>
          </span>
        </>
      )}
    </span>
  );
}

export const byComment = (p: Proposal): p is Proposal & { comment: number } => typeof p.comment === 'number';
