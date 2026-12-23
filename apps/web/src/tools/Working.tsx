import { Spinner } from '#src/ui/Loading.tsx';
// A command the app runs for the person, shown as one line that says it is going; its terminal opens below only when asked.
import { Unfold } from '#src/ui/Grow.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { ChevronDown, ChevronRight, TriangleAlert } from 'lucide-react';
import { useState } from 'react';
import { PaneTab } from '#src/tools/TerminalTab.tsx';

/** `label` says what runs ("Installing git…"), or with `failed` that it did not work. */
export function Working({ label, terminal, failed }: { label: string; terminal: string | null; failed?: boolean }) {
  const [open, setOpen] = useState(false);
  const keep = useKeepPlace(open);
  return (
    <div className="flex w-full flex-col gap-2">
      <div role="status" className="flex items-center gap-2 text-xs text-muted">
        {failed ? <TriangleAlert size={14} className="shrink-0 text-warning-text" /> : <Spinner className="shrink-0" />}
        <span>{label}</span>
        <button
          type="button"
          {...keep}
          aria-expanded={open}
          disabled={!terminal}
          onClick={() => setOpen(!open)}
          className="inline-flex items-center gap-0.5 hover:text-fg disabled:opacity-50"
        >
          {open ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
          Details
        </button>
      </div>
      <Unfold open={open && !!terminal} className="flex h-60 min-h-0 overflow-hidden rounded-md">
        {terminal && <PaneTab handle={terminal} label={label} />}
      </Unfold>
    </div>
  );
}
