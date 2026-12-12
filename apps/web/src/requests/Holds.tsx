// The tasks a Requests row holds up.
import type { PendingRequest } from '@handline/client';
import { TaskRefs } from '#src/ui/TaskRefs.tsx';

/** The tasks waiting behind a row, each a link; nothing when none. */
export function Holds({ p }: { p: PendingRequest }) {
  if (!p.holds?.length) return null;
  return (
    <span className="flex flex-wrap items-center gap-x-3 gap-y-1 px-2 pb-3 text-sm text-muted">
      <TaskRefs lead="Holds" ids={p.holds} />
    </span>
  );
}
