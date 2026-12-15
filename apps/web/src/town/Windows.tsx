// The town's windows (windows.ts holds them): at most two, floating over the picture in a place at its left and one at its right. A tab,
// link or tab bar let go on the picture goes to the place on that half, joining the window there; on another tab bar it joins that one.
// A window's maximize makes it as big as the town, and Esc makes it small again. On a phone's width the right one is a sheet below.
import { AnimatePresence } from 'framer-motion';
import { createContext, useContext, useRef, useState, type DragEvent, type PointerEvent, type ReactNode } from 'react';
import { type IconFor } from '#src/Workspace.tsx';
import { opensIn } from '#src/connection/clusters.tsx';
import { labelOf } from '#src/layout/kinds.tsx';
import { useOpensOver } from '#src/layout/openTab.tsx';
import { openTabsOf, useCarryOut } from '#src/layout/carry.ts';
import type { Asked } from '#src/layout/webFrom.ts';
import { PANE_PLACE } from '#src/layout/paneGrip.tsx';
import { CLOSED_KEPT, type Action } from '#src/layout/tree.ts';
import { DROP_AREA, halfAt, isTabDrag, readTabDrag, showBox } from '#src/ui/dnd.tsx';
import { useDropTarget } from '#src/ui/dropTarget.tsx';
import { useEscape } from '#src/ui/useEscape.ts';
import { useToastClear } from '#src/ui/toast.tsx';
import { FloatWindow } from '#src/town/FloatWindow.tsx';
import { stepTown } from '#src/town/history.ts';
import { SheetWindow, useWidth, useWindowGrip } from '#src/town/windowGrip.tsx';
import { useLooseKeys } from '#src/town/windowKeys.ts';
import { MOVES as STEPS } from '#src/layout/screenLayout.ts';
import {
  closedIn,
  GAP,
  WIN_MIN,
  WIN_MOST,
  WIN_W,
  focusIn,
  freeOf,
  holdsOpen,
  other,
  paneShowing,
  reduceWindows,
  sheetOf,
  SIDES,
  widthsIn,
  type ClosedWin,
  type Moving,
  type Side,
  type WindowAction,
  type Windows,
} from '#src/town/windows.ts';

const SCENE = 'scene';
/** What has the keys while the nearby window holds them: no pane of a window. */
const NEAR_KEYS = 'near';
/** The least width of town in view, in px, that toasts centre over; with less they centre over the whole window. */
const TOAST_ROOM = 400;

/** `show` opens something, a page from agent `from`, a new window going to `side` when given, else away from the press; `pin` keeps something in a window, at
 *  the right unless `side` says; `shows` says whether a tab bar has it on top, `keeps` whether one holds it at all; `narrow`: the town
 *  is as narrow as a phone. */
type Shown = {
  show: (opens: string, title: string, at?: { side?: Side; from?: string | null }) => void;
  pin: (opens: string, title: string, side?: Side) => void;
  shows: (opens: string) => boolean;
  keeps: (opens: string) => boolean;
  narrow: boolean;
  /** Where the nearby window floats, `width` px wide: the free place, the right first, else over the right window. */
  nearBox: { side: Side; width: number };
  /** The nearby window says whether it floats over the town now, so what sits at the bottom right stays clear of it. */
  nearUp: (up: boolean) => void;
  /** Whether the nearby window has the keys, as a window last pressed or brought up has them; `nearHold` gives them to it or takes them. */
  nearKeys: boolean;
  nearHold: (holds: boolean) => void;
  /** How much of the town's right the right window takes, in px: what sits at the bottom right stays left of it. */
  rightCover: number;
  /** And of its left, the left window. */
  leftCover: number;
};
const TownShown = createContext<Shown>({
  show: () => {},
  pin: () => {},
  shows: () => false,
  keeps: () => false,
  narrow: false,
  nearBox: { side: 'right', width: WIN_W },
  nearUp: () => {},
  nearKeys: false,
  nearHold: () => {},
  rightCover: 0,
  leftCover: 0,
});
/** Opens a tab in the town's windows (a person clicked, the founder's desk), says what a tab bar shows now and whether it is a phone's. */
export const useTownShown = () => useContext(TownShown);

/** The town's windows as seen from a joined cluster's office: what it opens carries `@<cluster>/`. */
export function ShownIn({ cluster, children }: { cluster: string; children: ReactNode }) {
  const up = useTownShown();
  const at = (opens: string) => opensIn(cluster, opens);
  const shown: Shown = {
    ...up,
    show: (opens, title, how) => up.show(at(opens), title, how),
    pin: (opens, title, side) => up.pin(at(opens), title, side),
    shows: (opens) => up.shows(at(opens)),
    keeps: (opens) => up.keeps(at(opens)),
  };
  return <TownShown.Provider value={shown}>{children}</TownShown.Provider>;
}

type SetWindows = (next: Windows | ((v: Windows) => Windows)) => void;

/** `windows`: the town's windows and their setter, kept by the town with where it is (history.ts). */
export function TownWindows({
  iconFor,
  windows: [w, setW],
  children,
}: {
  iconFor: IconFor;
  windows: readonly [Windows, SetWindows];
  children: ReactNode;
}) {
  // The pane last clicked, or the thing last brought up; the keys go to it while it is there, else to the first pane (focusIn).
  const [chosen, setChosen] = useState('');
  const [want, setWant] = useState<Asked | null>(null);
  const panesFocus = (want && paneShowing(w, want)?.id) || focusIn(w, chosen);
  // The nearby window takes the keys as it comes up or is pressed, and gives them back as a window is pressed or brought up.
  const [nearKeys, nearHold] = useState(false);
  const focus = nearKeys ? NEAR_KEYS : panesFocus;
  const setFocus = (pane: string) => {
    setChosen(pane);
    setWant(null);
    nearHold(false);
  };
  /** The keys go to the window what is asked comes up in, from the nearby window too. */
  const keysTo = ({ opens, from }: Asked) => {
    setWant({ opens, from });
    nearHold(false);
  };
  const area = useRef<HTMLDivElement>(null);
  // On a phone's width nothing floats: the left window joins the sheet under the picture.
  const { width, narrow } = useWidth(area, () => setW(sheetOf));
  // Where the town was last pressed: a window opened by that press goes to the place on the other side.
  const pressed = useRef<Side>('left');
  // What closed lately, newest last, for Cmd+Shift+T: not a place, so Back and Forward leave it as it is.
  const [closed, setClosed] = useState<ClosedWin[]>([]);
  const act = (a: WindowAction) => {
    const asked = a.type === 'tree' ? a.action : a;
    // Bringing something up is a step Back returns from, as on the main screen; moving and resizing windows is not.
    if (a.type === 'show' || a.type === 'reopen' || STEPS.has(asked.type as Action['type'])) stepTown();
    const gone = closedIn(w, a);
    if (gone) setClosed((c) => [...c, gone].slice(-CLOSED_KEPT));
    setW((v) => reduceWindows(v, a));
    // The keys follow what is brought up, and a tab picked by key keeps them in its pane.
    if (asked.type === 'show' || asked.type === 'open') keysTo(asked);
    if (asked.type === 'select') setFocus(asked.pane);
  };
  useEscape(() => act({ type: 'max', side: null }), { on: !!w.max && !narrow });
  const reopen = () => {
    const last = closed.at(-1);
    if (!last) return;
    setClosed((c) => c.slice(0, -1));
    act({ type: 'reopen', closed: last });
    const first = last.closed.tabs[0]?.tab;
    if (first?.opens) keysTo({ opens: first.opens, from: first.from });
  };
  useLooseKeys({ reopen, on: !panesFocus || nearKeys });
  const rect = () => area.current?.getBoundingClientRect() ?? new DOMRect(0, 0, 1, 1);
  const wides = widthsIn(width, w);
  /** The most a window's edge is dragged to: WIN_MOST of the town, and never onto the other window. */
  const mostOf = (side: Side) => {
    const room = width - 3 * GAP - wides[other(side)];
    return Math.min(Math.max(WIN_MIN, width * WIN_MOST), w[other(side)] ? room : width - 2 * GAP);
  };
  const coverOf = (side: Side) => (w[side] ? wides[side] + GAP : 0);
  /** The box on screen of the place at `side`: its window as drawn, or a new one's. */
  const boxOf = (side: Side) => {
    const r = rect();
    const wide = w[side] ? wides[side] : Math.min(WIN_W, mostOf(side));
    return { left: side === 'left' ? r.left + GAP : r.right - GAP - wide, top: r.top + GAP, width: wide, height: r.height - 2 * GAP };
  };
  /** Opens a tab: in the tab bar with the keys, else (the nearby window holding them) in a new window at `side`, or in the place away
   *  from the press. */
  const open: Shown['show'] = (opens, title, { side, from } = {}) =>
    act({
      type: 'show',
      opens,
      from,
      title,
      pane: nearKeys ? undefined : panesFocus,
      side: narrow ? 'right' : (side ?? other(pressed.current)),
    });
  // What opens from outside a tab bar (the status row's bell) opens here, not in the IDE behind.
  useOpensOver((opens, _how, made) => open(opens, labelOf(opens), { from: made?.from }));
  // Gone to the IDE, the windows' tabs open there as its own.
  useCarryOut('town', () => openTabsOf(SIDES.flatMap((s) => w[s]?.root ?? [])));
  const place = (what: Moving, side: Side) => act({ type: 'place', what, side: narrow ? 'right' : side });
  const grip = useWindowGrip({ w, narrow, act, place, boxOf, halfOf: (x) => (x < rect().left + rect().width / 2 ? 'left' : 'right') });
  const tree = (a: Action) => act({ type: 'tree', action: a });
  // A tab or a link dragged onto the picture goes to the place on the half it is let go on, outlined while held.
  const sceneDrop = useDropTarget({
    accepts: isTabDrag,
    onOver: (e) => showBox(boxOf(narrow ? 'right' : halfAt(e, e.currentTarget as HTMLElement))),
    onDrop: (e: DragEvent) => {
      const d = readTabDrag(e);
      if (!d) return;
      const side = halfAt(e, e.currentTarget as HTMLElement);
      if ('move' in d) return place({ from: d.move.pane, tabs: d.move.tabs ?? [d.move.tab], shown: d.move.tab }, side);
      // A thing dragged in is brought up as a click brings it up: a step Back returns from, with the keys.
      stepTown();
      place({ ...d.open, title: labelOf(d.open.opens) }, side);
      keysTo(d.open);
    },
  });
  const pin = (opens: string, title: string, side: Side = 'right') => {
    if (paneShowing(w, { opens })) return open(opens, title);
    act({ type: 'place', what: { opens, title }, side });
  };
  const [nearUp, setNearUp] = useState(false);
  const nearSide = narrow ? 'right' : (freeOf(w, 'right') ?? 'right');
  const nearWidth = w[nearSide] ? wides[nearSide] : Math.min(WIN_W, mostOf(nearSide));
  const nearCover = nearUp && nearSide === 'right' ? nearWidth + GAP : 0;
  const rightCover = narrow ? 0 : Math.max(coverOf('right'), nearCover);
  const leftCover = narrow ? 0 : Math.max(coverOf('left'), nearUp && nearSide === 'left' ? nearWidth + GAP : 0);
  const shown: Shown = {
    show: open,
    pin,
    shows: (opens) => !!paneShowing(w, { opens }),
    keeps: (opens) => holdsOpen(w, { opens }),
    narrow,
    nearBox: { side: nearSide, width: nearWidth },
    nearUp: setNearUp,
    // With no window left to hold them, the keys are the nearby window's.
    nearKeys: nearKeys || !panesFocus,
    nearHold,
    rightCover,
    leftCover,
  };
  // Toasts centre over the town left in view, so they do not sit on its zoom buttons by a window's edge; with too little left, over all.
  const toastRoom = width - leftCover - rightCover >= TOAST_ROOM;
  useToastClear(toastRoom ? leftCover : 0, toastRoom ? rightCover : 0);
  const notePress = (e: PointerEvent<HTMLDivElement>) => {
    pressed.current = e.clientX < rect().left + rect().width / 2 ? 'left' : 'right';
  };
  const sheet = narrow && w.right;
  return (
    <TownShown.Provider value={shown}>
      <div
        ref={area}
        {...{ [DROP_AREA]: '' }}
        onPointerDownCapture={notePress}
        className={`relative flex min-h-0 min-w-0 flex-1 ${narrow ? 'flex-col' : ''}`}
      >
        <div {...{ [PANE_PLACE]: SCENE }} className="relative flex min-h-0 min-w-0 flex-1" {...sceneDrop.handlers}>
          {children}
        </div>
        {sheet && (
          <SheetWindow win={sheet} focus={focus} onFocus={setFocus} dispatch={tree} reopen={reopen} iconFor={iconFor} grip={grip} />
        )}
        <AnimatePresence>
          {!narrow &&
            SIDES.map((side) => {
              const win = w[side];
              if (!win) return null;
              return (
                <FloatWindow
                  key={side}
                  win={win}
                  side={side}
                  wide={wides[side]}
                  most={mostOf(side)}
                  big={w.max === side ? width - 2 * GAP : null}
                  covered={!!w.max && w.max !== side}
                  focus={focus}
                  onFocus={setFocus}
                  dispatch={tree}
                  reopen={reopen}
                  iconFor={iconFor}
                  grip={grip}
                  onWidth={(px) => act({ type: 'width', side, w: px })}
                />
              );
            })}
        </AnimatePresence>
      </div>
    </TownShown.Provider>
  );
}
