// Requests' list keeps its place: In progress, Your turn and Done headers stay in view (pinned at the top, or at the foot while their rows are
// below) with an arrow toward their rows when none is in view; a press on a header goes to the top of its section; what comes or goes
// above the rows being looked at moves nothing; a new tab opens with Your turn at the top.
import { useKept } from '@handline/app-react';
import { createContext, useCallback, useContext, useEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react';

export type PinName = 'progress' | 'turn' | 'done';
type Arrow = 'up' | 'down' | null;
type Arrows = Partial<Record<PinName, Arrow>>;

/** A header's height, 2.25rem: pinned headers stack by it. */
const HEADER = 36;
export const HEADER_REM = '2.25rem';

/** Where a header sticks: In progress at the top, Your turn under it, Done under that; with their rows below, Done at the foot and
 * Your turn above it. */
export const PIN_STYLE: Record<PinName, CSSProperties> = {
  progress: { top: 0 },
  turn: { top: HEADER_REM, bottom: HEADER_REM },
  done: { top: `calc(${HEADER_REM} * 2)`, bottom: 0 },
};
/** How far down from the list's top a header sits once it is pinned there. */
const PIN_TOP: Record<PinName, number> = { progress: 0, turn: HEADER, done: HEADER * 2 };
/** What the headers take of the view above and below a section's rows. */
const INSET: Record<PinName, { top: number; bottom: number }> = {
  progress: { top: HEADER, bottom: HEADER * 2 },
  turn: { top: HEADER * 2, bottom: HEADER * 2 },
  done: { top: HEADER * 3, bottom: HEADER },
};

const PinCtx = createContext<{ arrows: Arrows; go: (name: PinName) => void }>({ arrows: {}, go: () => undefined });
export const usePin = () => useContext(PinCtx);

const scrollerOf = (el: HTMLElement | null) => el?.closest<HTMLElement>('.overflow-auto') ?? null;

const NOT_YET = false;

/** Wraps the list's sections. A new tab opens with Your turn at the top (`always`: each time it is opened); the tab then keeps its place. */
export function ListPlace({ always, children }: { always: boolean; children: ReactNode }) {
  const [seenBefore, setEntered] = useKept('entered', NOT_YET);
  const onEntered = () => setEntered(true);
  const content = useRef<HTMLDivElement>(null);
  const [arrows, setArrows] = useState<Arrows>({});
  const entered = useRef(onEntered);
  useEffect(() => {
    entered.current = onEntered;
  });
  const [want] = useState(always || !seenBefore);
  useEffect(() => {
    const area = scrollerOf(content.current);
    if (!area) return;
    // The scroll follows what is above the rows in view below, so the browser's own anchoring would move it a second time.
    area.style.overflowAnchor = 'none';
    const sentinel = (n: PinName) => area.querySelector<HTMLElement>(`[data-pin="${n}"]`);
    const rows = (n: PinName) => area.querySelector<HTMLElement>(`[data-pin-rows="${n}"]`);
    const topOf = (el: HTMLElement) => el.getBoundingClientRect().top - area.getBoundingClientRect().top;
    /** Whether a row of the section is in view, between the headers; null when it has none. */
    const view = (n: PinName): Arrow | 'in' | null => {
      const r = rows(n);
      if (!r || r.offsetHeight === 0) return null;
      const a = area.getBoundingClientRect();
      const b = r.getBoundingClientRect();
      const { top, bottom } = INSET[n];
      if (b.bottom > a.top + top && b.top < a.bottom - bottom) return 'in';
      return b.top >= a.bottom - bottom ? 'down' : 'up';
    };
    let anchor: { name: PinName; at: number } | null = null;
    let entering = false;
    const read = () => {
      const progress = view('progress');
      const turn = view('turn');
      const done = view('done');
      const arrow = (v: typeof turn): Arrow => (v === 'in' ? null : v);
      const next: Arrows = { progress: arrow(progress), turn: arrow(turn), done: arrow(done) };
      setArrows((was) => (was.progress === next.progress && was.turn === next.turn && was.done === next.done ? was : next));
      const name: PinName | null = turn === 'in' ? 'turn' : done === 'in' ? 'done' : null;
      const el = name && sentinel(name);
      anchor = name && el ? { name, at: topOf(el) } : null;
    };
    const size = new ResizeObserver(() => {
      const el = anchor && !entering ? sentinel(anchor.name) : null;
      if (anchor && el) {
        const moved = topOf(el) - anchor.at;
        if (Math.abs(moved) > 0.5) area.scrollTop += moved;
      }
      read();
    });
    const box = content.current;
    if (box) size.observe(box);
    area.addEventListener('scroll', read, { passive: true });
    // Opened at Your turn. What is below and the list's own rows arrive a moment later, so it is set again until the person's first move.
    let cleanup = () => undefined;
    if (want) {
      entering = true;
      entered.current();
      let moved = false;
      const stop = () => (moved = true);
      const moves = ['wheel', 'touchstart', 'pointerdown', 'keydown'] as const;
      moves.forEach((m) => area.addEventListener(m, stop, { once: true }));
      let tries = 0;
      const timer = setInterval(() => {
        tries += 1;
        const turn = sentinel('turn');
        if (!moved && turn && Math.abs(topOf(turn) - PIN_TOP.turn) > 1) area.scrollTop += topOf(turn) - PIN_TOP.turn;
        if (moved || tries >= 20) {
          entering = false;
          clearInterval(timer);
          moves.forEach((m) => area.removeEventListener(m, stop));
          read();
        }
      }, 100);
      cleanup = () => {
        clearInterval(timer);
        moves.forEach((m) => area.removeEventListener(m, stop));
      };
    }
    read();
    return () => {
      cleanup();
      area.style.overflowAnchor = '';
      area.removeEventListener('scroll', read);
      size.disconnect();
    };
  }, [want]);
  /** A header's section to the top: its header lands where it pins. */
  const go = useCallback((name: PinName) => {
    const area = scrollerOf(content.current);
    const el = area?.querySelector<HTMLElement>(`[data-pin="${name}"]`);
    if (!area || !el) return;
    const top = area.scrollTop + el.getBoundingClientRect().top - area.getBoundingClientRect().top - PIN_TOP[name];
    area.scrollTo({ top: Math.max(0, top), behavior: 'smooth' });
  }, []);
  return (
    <PinCtx.Provider value={{ arrows, go }}>
      <div ref={content} className="flex flex-col pb-4 text-sm" style={{ '--stick': `calc(${HEADER_REM} * 3)` } as CSSProperties}>
        {children}
      </div>
    </PinCtx.Provider>
  );
}
