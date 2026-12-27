// The unchanged lines a hunk's header hides above it (between two hunks, or before the first): one button on the header row reads
// them from the commit the diff is at, and they are drawn over it as plain lines.
import type { DiffRow } from '@handline/app-core/tasks';
import { useStore } from '@handline/app-react';
import { ChevronsUpDown } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { CodeHtml, langOf, lineHtml } from '#src/ui/code.tsx';

/** Where a task's file is read from: the commit its diff section ends at. */
export interface LineSource {
  task: number;
  repo: string;
  commit: string;
  path: string;
}

/** Most lines one press reads, as the daemon's read allows. */
const MOST_LINES = 2000;
const HUNK = /^@@ -\d+(?:,\d+)? \+(?<start>\d+)(?:,(?<count>\d+))? @@/;

/** The lines of the new file the hunk row `at` hides above it, as first and last; null when none are hidden. */
export function hiddenAbove(rows: readonly DiffRow[], at: number): { from: number; to: number } | null {
  const head = HUNK.exec(rows[at]?.text ?? '');
  if (rows[at]?.kind !== 'hunk' || !head) return null;
  const start = Number(head.groups?.start) + (head.groups?.count === '0' ? 1 : 0); // a hunk of no new lines names the line before it
  let before = 0;
  for (let i = at - 1; i >= 0; i--) {
    const no = rows[i].newNo;
    if (no !== undefined) {
      before = no;
      break;
    }
  }
  return start - 1 > before ? { from: before + 1, to: Math.min(start - 1, before + MOST_LINES) } : null;
}

const NUMBER = 'mr-3 inline-block w-12 bg-bg pr-2 text-right text-muted tabular-nums select-none';

/** The hunk row's own line, given a button to read the lines above it; once read they are drawn above the row and the button goes. */
export function UnchangedLines({
  source,
  from,
  to,
  children,
}: {
  source: LineSource;
  from: number;
  to: number;
  children: (button: ReactNode) => ReactNode;
}) {
  const { client } = useStore();
  const [state, setState] = useState<{ busy: boolean; failed: boolean; lines?: string[] }>({ busy: false, failed: false });
  // A page of the committed file is read once, when asked for; it is not a cache entry.
  const ask = () => {
    setState({ busy: true, failed: false });
    client.call('task.file', { ...source, from, to }).then(
      (r) => setState({ busy: false, failed: false, lines: r.lines }),
      () => setState({ busy: false, failed: true }),
    );
  };
  const { lines } = state;
  const lang = langOf(source.path);
  const count = to - from + 1;
  const button = !lines && (
    <button
      type="button"
      disabled={state.busy}
      onClick={ask}
      title={state.failed ? 'Did not load · try again' : `Show ${count} unchanged ${count === 1 ? 'line' : 'lines'}`}
      aria-label={`Show ${count} unchanged ${count === 1 ? 'line' : 'lines'}`}
      className="mr-3 inline-grid size-4 place-items-center rounded-sm align-middle text-muted outline-none hover:text-fg focus-visible:ring-2 focus-visible:ring-accent"
    >
      <ChevronsUpDown size={12} />
    </button>
  );
  return (
    <>
      {lines?.map((text, i) => (
        <div key={i} className="pr-3 whitespace-pre text-fg">
          <span className={NUMBER}>{from + i}</span> <CodeHtml html={lineHtml(text, lang)} text={text || ' '} />
        </div>
      ))}
      {children(button)}
    </>
  );
}
