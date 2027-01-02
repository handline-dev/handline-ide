// The town's windows (windows.ts holds them): at most two, floating over the picture in a place at its left and one at its right; two never
// overlap. A tab, link or tab bar let go on the picture goes to the place on that half, joining the window there; on another tab bar it
// joins that one, and at a side with no room it widens the window. On a phone's width the right one is a sheet below.
import { WindowNumber } from '#src/ui/KeyCap.tsx';
import { HOME, WINDOW } from '#src/ui/windows.ts';
import { AnimatePresence } from 'framer-motion';
import { createContext, useContext, useRef, useState, type DragEvent, type ReactNode } from 'react';
import { type IconFor } from '#src/Workspace.tsx';
import { opensIn } from '#src/connection/clusters.tsx';
import { labelOf } from '#src/layout/kinds.tsx';
import { useOpensOver } from '#src/layout/openTab.tsx';
import { openTabsOf, useCarryOut } from '#src/layout/carry.ts';
import type { Asked, RecordedServer } from '#src/layout/webFrom.ts';
import { PANE_PLACE, type Widen } from '#src/layout/paneGrip.tsx';
import { fitsOnScreen, paneMin } from '#src/layout/paneMin.ts';
import { CLOSED_KEPT, panes, type Action, type Edge } from '#src/layout/tree.ts';
import { carriedTabs, DROP_AREA, halfAt, isTabDrag, readTabDrag, showBox, type TabMove } from '#src/ui/dnd.tsx';
import { useDropTarget } from '#src/ui/dropTarget.tsx';
import { FloatWindow } from '#src/town/FloatWindow.tsx';
import { useCarry } from '#src/town/carryWindow.ts';
import { usePush } from '#src/town/pushWindow.ts';
import { stacked } from '#src/town/columns.ts';
import { NO_MOVE, useNearAlign, type NearMove } from '#src/town/nearAlign.ts';
import { useNearTab, type NearUp } from '#src/town/nearTab.ts';
import { usePinThen, type PinThen } from '#src/town/pinThen.ts';
import { useWindowBoxes } from '#src/town/windowBoxes.ts';
import { atTop, SheetWindow, useWidth, useWindowGrip } from '#src/town/windowGrip.tsx';
import { useLooseKeys } from '#src/town/windowKeys.ts';
import { useOpenSide } from '#src/town/openSide.ts';
import { useWindowWalk } from '#src/town/windowWalk.ts';
import { leaving } from '#src/ui/leave.ts';
import {
  closedIn,
  columnIn,
  EDGE,
  GAP,
  WIN_W,
  focusIn,
  leastOf,
  grownAs,
  mostIn,
  placedWidth,
  holdsOpen,
  paneShowing,
  reduceWindows,
  sheetOf,
  sideOf,
  takesAll,
  unfilled,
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

/** `show` opens something, a page from agent `from`, a new window going to `side` when given, else where openSide.ts puts it; `pin` keeps something in a window, at
 *  the right unless `side` says; `shows` says whether a tab bar has it on top, `paneOf` which one, `keeps` whether one holds it at all; `narrow`: the town
 *  is as narrow as a phone. */
type Shown = {
  /** `tab`: the IDE's id of the tab, which it keeps here (layout/carry.ts). */
  show: (opens: string, title: string, at?: { side?: Side; from?: string | null; running?: RecordedServer; tab?: string }) => void;
  /** `id`: the tab it is already, in the nearby window. */
  pin: (opens: string, title: string, at?: { side?: Side; id?: string }) => void;
  /** Pins what the nearby window shows and goes on in the window it became (pinThen.ts). */
  pinThen: PinThen;
  shows: (opens: string) => boolean;
  paneOf: (opens: string) => string | undefined;
  keeps: (opens: string, running?: RecordedServer) => boolean;
  narrow: boolean;
  /** Where the nearby window goes (nearIn): floating `width` px wide, or as a preview tab in tab bar `pane`. */
  nearBox: { side: Side; width: number; pane?: string; align: Side; inset: number };
  /** What a drop of the nearby window's handle does (nearAlign.ts). */
  nearMove: NearMove;
  /** The nearby window says what it shows now, so it is drawn as a preview tab where it does not float, and what sits at the bottom
   *  right stays clear of it where it does. */
  nearUp: (up: NearUp | null) => void;
  /** Whether the nearby window has the keys, as a window last pressed or brought up has them; `nearHold` gives them to it or takes them. */
  nearKeys: boolean;
  nearHold: (holds: boolean) => void;
  /** How much of the town's right the right window takes, in px: what sits at the bottom right stays left of it. */
  rightCover: number;
  /** And of its left, the left window. */
  leftCover: number;
  /** Slides the left window out of the town while `out`, and back as it was (arranging an office wants the room). */
  clearLeft: (out: boolean) => void;
};
const TownShown = createContext<Shown>({
  show: () => {},
  pin: () => {},
  pinThen: () => {},
  shows: () => false,
  paneOf: () => undefined,
  keeps: () => false,
  narrow: false,
  nearBox: { side: 'right', width: WIN_W, align: 'right', inset: 0 },
  nearMove: NO_MOVE,
  nearUp: () => {},
  nearKeys: false,
  nearHold: () => {},
  rightCover: 0,
  leftCover: 0,
  clearLeft: () => {},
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
    pin: (opens, title, how) => up.pin(at(opens), title, how),
    pinThen: (what, side, then) => up.pinThen({ ...what, opens: at(what.opens) }, side, then),
    shows: (opens) => up.shows(at(opens)),
    paneOf: (opens) => up.paneOf(at(opens)),
    keeps: (opens, running) => up.keeps(at(opens), running),
    nearUp: (near) => up.nearUp(near && { ...near, opens: at(near.opens) }),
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
  // The map pressed last: Back and Forward walk the town's places, not a window's tab.
  const [onMap, setOnMap] = useState(false);
  const setFocus = (pane: string) => {
    setChosen(pane);
    setWant(null);
    nearHold(false);
    setOnMap(false);
  };
  /** The keys go to the window what is asked comes up in, from the nearby window too. */
  const keysTo = ({ opens, from, running }: Asked) => {
    leaving();
    setWant({ opens, from, running });
    nearHold(false);
    setOnMap(false);
  };
  useWindowWalk(w, setW, onMap || nearKeys ? '' : panesFocus);
  const area = useRef<HTMLDivElement>(null);
  // On a phone's width nothing floats: the left window joins the sheet under the picture.
  const { width, narrow } = useWidth(area, () => setW(sheetOf));
  const min = paneMin.useValue();
  const nearTab = useNearTab({ w, width, min, narrow, keyed: sideOf(w, panesFocus) });
  // As a preview tab, it has the keys in its tab bar.
  const focus = nearKeys ? (nearTab.preview?.pane ?? NEAR_KEYS) : panesFocus;
  const placing = useOpenSide(area);
  // What closed lately, newest last, for Cmd+Shift+T: not a place, so Back and Forward leave it as it is.
  const [closed, setClosed] = useState<ClosedWin[]>([]);
  // Each window keeps its key as the two swap, so it slides across with what it shows; the one carried slides over the other.
  const [keys, setKeys] = useState<Record<Side, string>>({ left: 'left', right: 'right' });
  const [lifted, setLifted] = useState<string | null>(null);
  // The window whose grip carries it follows the pointer, over the other one.
  const { carried, carry, move, shiftOf } = useCarry(keys);
  // The tab last taken from the nearby window: the window it comes up in was on screen already.
  const [fromNear, setFromNear] = useState('');
  const act = (wanted: WindowAction) => {
    const a = nearTab.through(wanted);
    if (!a) return;
    // A fill is a place then a top: the window comes up after both.
    if (a.type !== 'top') setFromNear(a.type === 'place' && 'opens' in a.what ? (a.what.id ?? '') : '');
    if (a.type === 'swap') setKeys((k) => ({ left: k.right, right: k.left }));
    const asked = a.type === 'tree' ? a.action : a;
    const grow = a.type === 'tree' ? growFor(a.action) : null;
    const gone = closedIn(w, a);
    placing.noteAct(w, a);
    if (gone) setClosed((c) => [...c, gone].slice(-CLOSED_KEPT));
    setW((v) => reduceWindows(v, grow && a.type === 'tree' ? { ...a, grow } : a));
    // The keys follow what is brought up, and a tab picked by key keeps them in its pane.
    if (asked.type === 'show' || asked.type === 'open') keysTo(asked);
    if (asked.type === 'select') setFocus(asked.pane);
  };
  const reopen = () => {
    const last = closed.at(-1);
    if (!last) return;
    setClosed((c) => c.slice(0, -1));
    act({ type: 'reopen', closed: last });
    const first = last.closed.tabs[0]?.tab;
    if (first?.opens) keysTo({ opens: first.opens, from: first.from, running: first.running });
  };
  // A preview tab holding the keys has them in its window, which reopens a close itself.
  useLooseKeys({ reopen, on: !panesFocus || (nearKeys && !nearTab.preview) });
  const wides = widthsIn(width, w, min);
  const push = usePush({ width, w, min, act });
  // What floats over the town keeps clear of the windows at their own widths while one fills the room.
  const clearOf = w.fill ? widthsIn(width, unfilled(w), min) : wides;
  const [cleared, clearLeft] = useState(false);
  const coverOf = (side: Side) => (side === 'left' && cleared ? 0 : w[side]?.hidden ? EDGE : w[side] ? clearOf[side] + GAP : 0);
  const { rect, boxOf, boxIn } = useWindowBoxes({ area, width, w, min });
  const { near, floats: nearUp } = nearTab;
  const nearSide = narrow ? 'right' : near.side;
  const nearWidth = near.width;
  /** The room for a new column at `edge` of `pane`, where the pane has none and its window can widen; `tabs`: what is carried there. */
  const columnAt = (pane: string, edge: Edge, tabs: TabMove | null) => {
    const side = sideOf(w, pane);
    if (!side || narrow || (edge !== 'left' && edge !== 'right') || fitsOnScreen(pane, edge)) return null;
    const leaving = tabs && takesAll(w, tabs.pane, tabs.tabs ?? [tabs.tab]) ? tabs.pane : undefined;
    if (leaving === pane) return null;
    return columnIn({ width, w, side, min, beside: nearUp ? nearWidth : 0, leaving });
  };
  const growFor = (a: Action) => {
    if ((a.type !== 'open' && a.type !== 'move') || !a.to.edge) return null;
    return columnAt(a.to.pane, a.to.edge, a.type === 'move' ? { pane: a.from, tab: a.tab, tabs: a.tabs } : null);
  };
  const widen: Widen = (pane, edge) => {
    const grow = columnAt(pane, edge, carriedTabs());
    const paneBox = (id: string) => document.querySelector(`[data-pane="${CSS.escape(id)}"]`)?.getBoundingClientRect();
    const at = paneBox(pane);
    const side = sideOf(w, pane);
    if (!grow || !at || !side || (edge !== 'left' && edge !== 'right')) return null;
    const r = rect();
    // Beside the pane it was stacked with, the column is as tall as both.
    const pair = grow.leaving && stacked(w[side]!.root, pane, grow.leaving) ? paneBox(grow.leaving) : at;
    const [top, bottom] = [Math.min(at.top, pair?.top ?? at.top), Math.max(at.bottom, pair?.bottom ?? at.bottom)];
    const next = grownAs(w[side]!, { pane, edge, grow });
    const left = side === 'right' ? r.right - GAP - next.w : r.left + GAP;
    return {
      column: { left: left + next.left, top, width: grow.add, height: bottom - top },
      window: { left, top: r.top + GAP, width: next.w, height: r.height - 2 * GAP },
    };
  };
  /** Opens a tab: in the tab bar with the keys, else (the nearby window holding them) in a new window at `side`, or in the place
   *  openSide.ts picks. */
  const open: Shown['show'] = (opens, title, { side, from, running, tab } = {}) =>
    act({
      type: 'show',
      opens,
      from,
      running,
      title,
      id: tab,
      pane: nearKeys ? undefined : panesFocus,
      side: narrow
        ? 'right'
        : (side ?? placing.sideFor(w, (s) => placedWidth({ width, w, min, side: s, what: { opens, title, from, running } }))),
    });
  // What opens from outside a tab bar (the status row's bell) opens here, not in the IDE behind.
  useOpensOver((opens, _how, made) => open(opens, labelOf(opens), { from: made?.from, running: made?.running, tab: made?.id }));
  // Gone to the IDE, the windows' tabs open there as its own.
  useCarryOut('town', () => openTabsOf(SIDES.flatMap((s) => w[s]?.root ?? [])));
  const place = (what: Moving, side: Side) => act({ type: 'place', what, side: narrow ? 'right' : side });
  const grip = useWindowGrip({
    w,
    narrow,
    act,
    place,
    boxOf,
    boxIn,
    town: rect,
    lift: (side) => setLifted(keys[side]),
    carry: (side) => {
      carry(side);
      if (side) setLifted(keys[side]);
    },
    move,
    widen,
    halfOf: (x) => (x < rect().left + rect().width / 2 ? 'left' : 'right'),
  });
  const tree = (a: Action) => act({ type: 'tree', action: a });
  /** What a tab carried to the town's top does let go there: its window gets all the room, showing it; null: it is let go elsewhere. */
  const toppedBy = (e: DragEvent, { pane, tab }: TabMove) => {
    const side = sideOf(w, pane);
    return side && !narrow && atTop({ x: e.clientX, y: e.clientY }, rect()) ? ({ type: 'top', side, tab: { pane, tab } } as const) : null;
  };
  // A tab or a link dragged onto the picture goes to the place on the half it is let go on, outlined while held; a tab at the top fills.
  const sceneDrop = useDropTarget({
    accepts: isTabDrag,
    onOver: (e) => {
      const tabs = carriedTabs();
      const top = tabs && toppedBy(e, tabs);
      // Without the tab: the Nearby preview carried is not one of the window's own until it is let go.
      const filled = top && reduceWindows(w, { type: 'top', side: top.side });
      if (filled) return showBox(boxIn(filled, top.side));
      showBox(boxOf(narrow ? 'right' : halfAt(e, e.currentTarget as HTMLElement)));
    },
    onDrop: (e: DragEvent) => {
      const d = readTabDrag(e);
      if (!d) return;
      const side = halfAt(e, e.currentTarget as HTMLElement);
      const top = 'move' in d && toppedBy(e, d.move);
      if (top) {
        act(top);
        return setFocus(top.tab.pane);
      }
      if ('move' in d) return place({ from: d.move.pane, tabs: d.move.tabs ?? [d.move.tab], shown: d.move.tab }, side);
      // A thing dragged in is brought up as a click brings it up, with the keys.
      place({ ...d.open, title: labelOf(d.open.opens) }, side);
      keysTo(d.open);
    },
  });
  const pin: Shown['pin'] = (opens, title, { side = 'right', id } = {}) => {
    if (paneShowing(w, { opens })) return open(opens, title);
    act({ type: 'place', what: { opens, title, id }, side });
  };
  const pinThen = usePinThen({ w, pin, dispatch: tree, focus: setFocus });
  const pinTo: NearMove['pinTo'] = ({ opens, title, pane, id }) => act({ type: 'show', opens, title, pane, id });
  const placed = useNearAlign({ side: nearSide, width: nearWidth, narrow, coverOf, rect, pinTo, act });
  const rightCover = narrow ? 0 : Math.max(coverOf('right'), nearUp ? placed.coverAt('right') : 0);
  const leftCover = narrow ? 0 : Math.max(coverOf('left'), nearUp ? placed.coverAt('left') : 0);
  const shown: Shown = {
    show: open,
    pin,
    pinThen,
    shows: (opens) => !!paneShowing(w, { opens }),
    paneOf: (opens) => paneShowing(w, { opens })?.id,
    keeps: (opens, running) => holdsOpen(w, { opens, running }),
    narrow,
    nearBox: { side: nearSide, width: nearWidth, pane: narrow ? undefined : near.pane, align: placed.align, inset: placed.inset },
    nearMove: placed.move,
    nearUp: nearTab.report,
    // With no window left to hold them, the keys are the nearby window's.
    nearKeys: nearKeys || !panesFocus,
    nearHold,
    rightCover,
    leftCover,
    clearLeft,
  };
  const sheet = narrow && w.right;
  return (
    <TownShown.Provider value={shown}>
      {/* Clipped, not hidden: a window still sliding in hangs over the edge, and focus or a scroll into view inside it would
          scroll a hidden overflow and shove the whole town sideways. */}
      <div
        ref={area}
        {...{ [DROP_AREA]: '' }}
        onPointerDownCapture={placing.notePress}
        className={`relative flex min-h-0 min-w-0 flex-1 overflow-clip ${narrow ? 'flex-col' : ''}`}
      >
        {/* A press moving over the picture would select every name on it, and a tab dragged then would carry them. */}
        <Picture handlers={sceneDrop.handlers} onPress={() => setOnMap(true)}>
          {children}
        </Picture>
        {sheet && (
          <SheetWindow win={sheet} focus={focus} onFocus={setFocus} dispatch={tree} reopen={reopen} iconFor={iconFor} grip={grip} />
        )}
        <AnimatePresence>
          {!narrow &&
            // In the order of their keys, which a swap leaves as it is: a window moved in the page would lose its focus and scroll.
            [...SIDES]
              .sort((a, b) => keys[a].localeCompare(keys[b]))
              .map((side) => {
                const win = nearTab.shown[side];
                if (!win) return null;
                return (
                  <FloatWindow
                    key={keys[side]}
                    win={win}
                    side={side}
                    town={width}
                    lifted={lifted === keys[side]}
                    carried={carried === side}
                    shift={shiftOf(keys[side])}
                    wide={w.fill === side ? width : wides[side]}
                    edgeless={w.fill === side}
                    least={leastOf(win, min)}
                    most={mostIn({ width, w, side, min })}
                    folded={w.folded === side}
                    slidOut={cleared && side === 'left'}
                    focus={focus}
                    onFocus={setFocus}
                    dispatch={tree}
                    reopen={reopen}
                    iconFor={iconFor}
                    grip={grip}
                    onUnfold={() => act({ type: 'fill', side: null })}
                    onUnhide={() => act({ type: 'unhide', side })}
                    onWidth={(px) => push.done(side, px)}
                    onDrag={(px) => push.drag(side, px)}
                    onDragOff={() => push.off(side)}
                    cap={push.cap(side)}
                    there={panes(win.root).some((p) => p.tabs.some((t) => t.id === fromNear))}
                  />
                );
              })}
        </AnimatePresence>
      </div>
    </TownShown.Provider>
  );
}

/** The town's picture: window 0, where the keys walk the founder. */
function Picture({
  handlers,
  onPress,
  children,
}: {
  handlers: ReturnType<typeof useDropTarget>['handlers'];
  onPress: () => void;
  children: ReactNode;
}) {
  return (
    <div
      {...{ [PANE_PLACE]: SCENE, [WINDOW]: HOME }}
      tabIndex={-1}
      onPointerDown={onPress}
      className="relative flex min-h-0 min-w-0 flex-1 outline-none select-none"
      {...handlers}
    >
      <span className="absolute top-2 left-2 z-30">
        <WindowNumber className="rounded-md border border-border bg-bg py-1 pr-1 pl-2" />
      </span>
      {children}
    </div>
  );
}
