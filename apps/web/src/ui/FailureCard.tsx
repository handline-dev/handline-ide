import { ChevronRight, CircleAlert } from 'lucide-react';
import { type ReactNode, useState } from 'react';

/** A failure as a dialog or pane says it: one plain line, Details beside it for the raw reason. */
export type Failure = { line: string; details?: string };

/** A soft red card above a dialog's buttons: the refusal of the action it started, keeping what was typed; no toast says it again. */
export function FailureCard({ failure, actions }: { failure: Failure; actions?: ReactNode }) {
  const [open, setOpen] = useState(false);
  const more = failure.details && failure.details !== failure.line ? failure.details : undefined;
  return (
    // eslint-disable-next-line actions/alert -- the agreed design's in-sheet error card, which keeps what was typed
    <div role="alert" className="flex flex-col gap-1 rounded-md border border-danger/30 bg-danger/10 px-3 py-2 text-sm text-danger">
      <span className="flex items-center gap-2">
        <CircleAlert size={14} className="shrink-0" />
        <span className="min-w-0 flex-1 break-words">{failure.line}</span>
        {more && (
          <button type="button" onClick={() => setOpen(!open)} className="flex items-center gap-0.5 text-xs text-muted hover:text-fg">
            Details
            <ChevronRight size={12} className={open ? 'rotate-90' : ''} />
          </button>
        )}
        {actions && <span className="flex shrink-0 gap-2">{actions}</span>}
      </span>
      {open && more && <span className="break-words pl-6 text-xs text-muted">{more}</span>}
    </div>
  );
}
