// The unchanged lines a hunk's header hides above it (between two hunks, or before the first), and those after the last hunk: a short gap
// opens whole from one button on the header row; a long one opens a page at a time from above or below, or all at once. They are read from
// the commit the diff is at and drawn around the row as plain lines.
import type { DiffRow } from '@handline/app-core/tasks';
import { useStore } from '@handline/app-react';
import { ChevronDown, ChevronsUpDown, ChevronUp } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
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
/** How many lines one arrow opens; a gap of this many or fewer opens whole. */
const PAGE = 20;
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
  return start - 1 > before ? { from: before + 1, to: start - 1 } : null;
}

const NUMBER = 'mr-3 inline-block w-12 bg-bg pr-2 text-right text-muted tabular-nums select-none';
const ARROW =
  'mr-1 inline-grid size-4 place-items-center rounded-sm align-middle text-muted outline-none hover:text-fg focus-visible:ring-2 focus-visible:ring-accent disabled:opacity-50';

/** What a row of hidden lines is drawn with: arrows for its number gutter, a line for its right end, and whether it is spent. */
export interface GapParts {
  gutter: ReactNode;
  aside: ReactNode;
  gone: boolean;
}

function Lines({ lines, from, lang }: { lines: string[]; from: number; lang: ReturnType<typeof langOf> }) {
  return lines.map((text, i) => (
    <div key={i} className="pr-3 whitespace-pre text-fg">
      <span className={NUMBER}>{from + i}</span> <CodeHtml html={lineHtml(text, lang)} text={text || ' '} />
    </div>
  ));
}

function Arrow({
  label,
  failed,
  busy,
  onClick,
  children,
}: {
  label: string;
  failed: boolean;
  busy: boolean;
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      disabled={busy}
      onClick={onClick}
      title={failed ? 'Did not load · try again' : label}
      aria-label={label}
      className={ARROW}
    >
      {children}
    </button>
  );
}

/** What is left, and the underlined way to open it all. */
function Aside({ left, whole, all, busy }: { left: number; whole: boolean; all: () => void; busy: boolean }) {
  return (
    <span className="float-right pl-3 text-xs text-muted">
      {left} hidden
      {!whole && (
        <>
          {' · '}
          <button
            type="button"
            disabled={busy}
            onClick={all}
            className="underline outline-none hover:text-fg focus-visible:ring-2 focus-visible:ring-accent"
          >
            Show all
          </button>
        </>
      )}
    </span>
  );
}

/** A page of the committed file is read once, when asked for; it is not a cache entry. */
function useRead(source: LineSource) {
  const { client } = useStore();
  const [state, setState] = useState({ busy: false, failed: false });
  const read = async (from: number, to: number): Promise<string[] | null> => {
    setState({ busy: true, failed: false });
    try {
      const r = await client.call('task.file', { ...source, from, to });
      setState({ busy: false, failed: false });
      return r.lines;
    } catch {
      setState({ busy: false, failed: true });
      return null;
    }
  };
  return { ...state, read, client };
}

/** The hunk row's own line, given the arrows that read the lines it hides above it: with `from` to `to` the gap. A gap of a page or less
 * opens whole; a longer one a page at a time, from just under the change above (down) or just above this hunk (up). */
export function UnchangedLines({
  source,
  from,
  to,
  children,
}: {
  source: LineSource;
  from: number;
  to: number;
  children: (parts: GapParts) => ReactNode;
}) {
  const { busy, failed, read } = useRead(source);
  const [top, setTop] = useState<string[]>([]);
  const [bottom, setBottom] = useState<string[]>([]);
  const lang = langOf(source.path);
  const left = to - from + 1 - top.length - bottom.length;
  const whole = to - from + 1 <= PAGE;
  const first = from + top.length;
  const last = to - bottom.length;
  const down = async (most: number) => {
    const got = await read(first, Math.min(first + most - 1, last));
    if (got) setTop((was) => [...was, ...got]);
  };
  const up = async () => {
    const got = await read(Math.max(last - PAGE + 1, first), last);
    if (got) setBottom((was) => [...got, ...was]);
  };
  const all = () => void down(MOST_LINES);
  const noun = (n: number) => `${n} ${n === 1 ? 'line' : 'lines'}`;
  const gutter =
    left > 0 &&
    (whole ? (
      <Arrow label={`Show ${noun(left)}`} failed={failed} busy={busy} onClick={all}>
        <ChevronsUpDown size={12} />
      </Arrow>
    ) : (
      <>
        {from > 1 && (
          <Arrow label={`Show ${PAGE} lines below`} failed={failed} busy={busy} onClick={() => void down(PAGE)}>
            <ChevronDown size={12} />
          </Arrow>
        )}
        <Arrow label={`Show ${PAGE} lines above`} failed={failed} busy={busy} onClick={() => void up()}>
          <ChevronUp size={12} />
        </Arrow>
      </>
    ));
  return (
    <>
      <Lines lines={top} from={from} lang={lang} />
      {children({ gutter, aside: left > 0 && <Aside left={left} whole={whole} all={all} busy={busy} />, gone: left <= 0 })}
      <Lines lines={bottom} from={last + 1} lang={lang} />
    </>
  );
}

/** What the file holds after the last hunk's last line `after`: one row with an arrow for the next page and Show all, drawn only once
 * the file is known to go on (a read of the line after it says how long the file is). `rowClass` is the hunk row's look. */
export function TrailingLines({ source, after, rowClass }: { source: LineSource; after: number; rowClass: string }) {
  const { busy, failed, read } = useRead(source);
  const [total, setTotal] = useState(0);
  const [lines, setLines] = useState<string[]>([]);
  const { client } = useStore();
  const { task, repo, commit, path } = source;
  useEffect(() => {
    let live = true;
    client.call('task.file', { task, repo, commit, path, from: after + 1, to: after + 1 }).then(
      (r) => live && setTotal(r.total),
      () => undefined,
    );
    return () => void (live = false);
  }, [client, task, repo, commit, path, after]);
  const first = after + lines.length + 1;
  const left = total - after - lines.length;
  const more = async (most: number) => {
    const got = await read(first, Math.min(first + most - 1, total));
    if (got) setLines((was) => [...was, ...got]);
  };
  return (
    <>
      <Lines lines={lines} from={after + 1} lang={langOf(source.path)} />
      {left > 0 && (
        <div className={rowClass}>
          <span className="mr-3 inline-block w-12 bg-bg pr-2 text-right select-none">
            <Arrow label={`Show ${PAGE} lines below`} failed={failed} busy={busy} onClick={() => void more(PAGE)}>
              <ChevronDown size={12} />
            </Arrow>
          </span>
          <Aside left={left} whole={false} all={() => void more(MOST_LINES)} busy={busy} />
        </div>
      )}
    </>
  );
}
