// A diff as one long view: every file open one after another, only those near the screen drawn (virtualized), and a file index
// beside it to find and jump to a file. Narrower than the index and a readable diff, the index opens over the diff from a bar.
import { fileEstimate, fileMostShown } from '@handline/app-core/tasks';
import { useVirtualizer } from '@tanstack/react-virtual';
import { List, X } from 'lucide-react';
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react';
import { FileIndex } from '#src/changes/FileIndex.tsx';
import { DiffCount } from '#src/ui/DiffCount.tsx';
import { useSize } from '#src/ui/useSize.ts';

export type ViewFile = { key: string; path: string; added?: number; deleted?: number; comments?: number };

/** Below this width of the view itself (not the window) the index leaves the side for the bar. */
const NARROW = 700;
const BAR = 40;
/** A file asked for from elsewhere: dispatch on the view's element, detail the path. */
export const REVEAL = 'reveal-file';

const scrollParent = (el: HTMLElement | null): HTMLElement | null => {
  for (let p = el?.parentElement; p; p = p.parentElement) if (/(auto|scroll)/.test(getComputedStyle(p).overflowY)) return p;
  return null;
};

export function DiffView({
  files,
  picker,
  render,
}: {
  files: ViewFile[];
  /** What is above the index: the commit picker. */
  picker?: ReactNode;
  render: (i: number) => ReactNode;
}) {
  'use no memo'; // the virtualizer hands back one mutable object, which the compiler would keep stale
  const root = useRef<HTMLDivElement>(null);
  const [, setScroller] = useState<HTMLElement | null>(null);
  // Read by the virtualizer at once, so a jump asked for in the same commit finds it.
  const scrollEl = useRef<HTMLElement | null>(null);
  const [margin, setMargin] = useState(0);
  const [height, setHeight] = useState(600);
  const [index, setIndex] = useState(false);
  const width = useSize(root, (el) => el.clientWidth, 0);
  const narrow = width > 0 && width < NARROW;
  // Where the view starts in its scroller, and the scroller's height, read again whenever what is above the view or the pane resizes.
  useLayoutEffect(() => {
    const s = scrollParent(root.current);
    const el = root.current;
    setScroller(s);
    scrollEl.current = s;
    if (!s || !el) return;
    const read = () => {
      setMargin(el.getBoundingClientRect().top - s.getBoundingClientRect().top + s.scrollTop);
      setHeight(s.clientHeight);
    };
    read();
    const ro = new ResizeObserver(read);
    ro.observe(s);
    for (const c of s.children) ro.observe(c);
    return () => ro.disconnect();
  }, []);
  // eslint-disable-next-line react-hooks/incompatible-library -- this component opts out of the compiler above
  const v = useVirtualizer({
    count: files.length,
    getScrollElement: () => scrollEl.current,
    estimateSize: (i) => fileEstimate((files[i]?.added ?? 0) + (files[i]?.deleted ?? 0)),
    getItemKey: (i) => files[i]?.key ?? i,
    overscan: 2,
    scrollMargin: margin + (narrow ? BAR : 0),
    gap: 12,
    // A jump in the narrow form lands below the bar, not under it.
    scrollPaddingStart: narrow ? BAR : 0,
  });
  const top = (v.scrollOffset ?? 0) - v.options.scrollMargin + (narrow ? BAR : 0);
  // The file the index marks is the one that shows most in the pane, whatever was clicked.
  const current = fileMostShown(
    v.measurementsCache.map((m) => ({ start: m.start - v.options.scrollMargin, end: m.end - v.options.scrollMargin })),
    top,
    top + height - (narrow ? BAR : 0),
  );
  // A file picked in the index lights up and fades, so it is plain which one it is; n restarts the fade on a second pick.
  const [flash, setFlash] = useState<{ i: number; n: number } | null>(null);
  const go = (i: number) => {
    v.scrollToIndex(i, { align: 'start' });
    setFlash((f) => ({ i, n: (f?.n ?? 0) + 1 }));
    setIndex(false);
  };
  useEffect(() => {
    const el = root.current;
    const on = (e: Event) => {
      const i = files.findIndex((f) => f.path === (e as CustomEvent<string>).detail);
      if (i >= 0) v.scrollToIndex(i, { align: 'start' });
    };
    el?.addEventListener(REVEAL, on);
    return () => el?.removeEventListener(REVEAL, on);
  });
  // The marked file stays in sight in the index, which scrolls on its own.
  const side = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const box = side.current;
    const b = box?.querySelector<HTMLElement>('[aria-current]');
    if (!box || !b) return;
    if (b.offsetTop < box.scrollTop) box.scrollTop = b.offsetTop - 100;
    else if (b.offsetTop + b.offsetHeight > box.scrollTop + box.clientHeight)
      box.scrollTop = b.offsetTop + b.offsetHeight - box.clientHeight + 8;
  }, [current, index, narrow]);
  const list = <FileIndex picker={picker} files={files} current={current} onPick={go} />;
  const cur = files[current];
  return (
    <div
      ref={root}
      data-diff-view
      className="relative flex min-w-0 items-start gap-3"
      style={{ '--diff-sticky': narrow ? `${BAR}px` : '0px' } as never}
    >
      {!narrow && (
        <div ref={side} className="sticky top-0 flex w-64 shrink-0 flex-col overflow-y-auto" style={{ maxHeight: height }}>
          {list}
        </div>
      )}
      <div className="min-w-0 flex-1">
        {narrow && (
          <div className="sticky top-0 z-20 flex items-center gap-2 border-b border-border bg-bg px-1" style={{ height: BAR }}>
            <span className="min-w-0 flex-1 truncate font-mono text-xs text-fg">{cur?.path.split('/').pop()}</span>
            {cur && <DiffCount added={cur.added} deleted={cur.deleted} />}
            <button
              type="button"
              onClick={() => setIndex(!index)}
              aria-pressed={index}
              className="flex shrink-0 items-center gap-1 rounded-md border border-border px-2 py-0.5 text-xs whitespace-nowrap text-fg hover:bg-hover"
            >
              {index ? <X size={12} /> : <List size={12} />}
              {index ? 'Close' : `Files ${files.length}`}
            </button>
            {index && (
              <div
                ref={side}
                className="absolute top-full right-0 left-0 overflow-y-auto border-b border-border bg-bg p-1"
                style={{ maxHeight: height - BAR }}
              >
                {list}
              </div>
            )}
          </div>
        )}
        <div className="relative w-full" style={{ height: v.getTotalSize() }}>
          {v.getVirtualItems().map((item) => (
            <div
              key={item.key}
              data-index={item.index}
              ref={v.measureElement}
              className="absolute left-0 w-full"
              // top, not a transform: a sticky header inside is placed by the box's laid-out position
              style={{ top: item.start - v.options.scrollMargin }}
            >
              {render(item.index)}
              {flash?.i === item.index && (
                <div key={flash.n} aria-hidden className="just-changed pointer-events-none absolute inset-0 z-10 rounded-md" />
              )}
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
