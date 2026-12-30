// What a Share does, as one list of points: in its windows and in the Requests detail.
import type { ReactNode } from 'react';

/** `lead`: the condition all the points wait on. `children` are the list's `li`s. */
export function Points({ lead, children }: { lead?: string; children: ReactNode }) {
  return (
    <div className="text-sm">
      {lead && <p className="pb-1">{lead}</p>}
      <ul className="flex list-disc flex-col gap-1 pl-5">{children}</ul>
    </div>
  );
}
