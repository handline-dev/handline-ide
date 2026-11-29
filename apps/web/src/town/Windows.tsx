// The town's windows around its picture (windows.ts holds them as data): full-height tab bars floating over it, and tab bars docked on
// its left, its right or both, at the share its divider was left at. What is opened floats (on a phone's width, a sheet under the
// picture). Each tab bar is the app's own (Workspace.tsx). A tab, a link or a whole bar (its handle, layout/paneGrip.tsx) let go on open
// space floats there; on the picture's left or right edge it docks there; on another bar it joins it. The handle's menu does the same.
import { AnimatePresence, motion } from 'framer-motion';
import { AppWindow, PanelLeft, PanelRight, Pin, PinOff, X } from 'lucide-react';
import {
  createContext,
  useContext,
  useEffect,
  useEffectEvent,
  useRef,
  useState,
  type DragEvent,
  type ReactNode,
  type RefObject,
} from 'react';
import { Workspace, type Grip, type IconFor } from '#src/Workspace.tsx';
import { labelOf } from '#src/layout/kinds.tsx';
import { PaneFocused, useOpensOver } from '#src/layout/openTab.tsx';
import { PANE_PLACE, type At, type PaneDrop } from '#src/layout/paneGrip.tsx';
import { holds, panes, stepRatio, type Action, type Pane } from '#src/layout/tree.ts';
import { spring } from '#src/motion.ts';
import { DROP_AREA, isTabDrag, readTabDrag, showBox, showZone, sideAt } from '#src/ui/dnd.tsx';
import { useDropTarget } from '#src/ui/dropTarget.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { MenuItem, MenuSeparator } from '#src/ui/Menu.tsx';
import { Splitter } from '#src/ui/Splitter.tsx';
import { boundsIn, clearLeft, GAP } from '#src/town/clear.ts';
import { FloatWindow } from '#src/town/FloatWindow.tsx';
import { stepTown, useTownFull } from '#src/town/history.ts';
import { createStore } from '#src/persist/store.ts';
import { MOVES as STEPS } from '#src/layout/screenLayout.ts';
import {
  DOCKS_MOST,
  FLOAT_W,
  focusIn,
  holdsOpen,
  kept,
  nearFloat,
  paneShowing,
  reduceWindows,
  sharesOf,
  sheetOf,
  sideOf,
  spotAway,
  type Moving,
  type Side,
  type WindowAction,
  type Windows,
} from '#src/town/windows.ts';

/** Below this share the dock is let go of and closes, as a split view's side pushed off the screen. */
const CLOSES = 0.18;
const SCENE = 'scene';

/** `pin` keeps something in a tab bar docked on the right, beside the picture; `shows` says whether a tab bar has it on top, `keeps`
 *  whether one holds it at all, the nearby window aside; `narrow`: the town is as narrow as a phone; `near` puts what the founder
 *  stands beside in the nearby window (none takes it away), and `nearShows` is what that window shows. */
type Shown = {
  show: (opens: string, title: string) => void;
  pin: (opens: string, title: string) => void;
  shows: (opens: string) => boolean;
  keeps: (opens: string) => boolean;
  narrow: boolean;
  near: (opens: string | null, title: string) => void;
  nearShows: string | null;
};
const TownShown = createContext<Shown>({
  show: () => {},
  pin: () => {},
  shows: () => false,
  keeps: () => false,
  narrow: false,
  near: () => {},
  nearShows: null,
});
/** Opens a tab in the town's windows (a person clicked, the founder's desk), says what a tab bar shows now and whether it is a phone's. */
export const useTownShown = () => useContext(TownShown);

/** Narrower than this, the town is a phone's: the dock goes under the picture. */
const PHONE = 640;
/** Not yet laid out (a width of none) is not narrow: the floats would join the sheet for good. */
const isNarrow = (width: number) => width > 0 && width < PHONE;
/** The town's width in px; `onNarrow` is called while it is as narrow as a phone. */
function useWidth(area: RefObject<HTMLDivElement | null>, onNarrow: () => void) {
  const [width, setWidth] = useState(0);
  const became = useEffectEvent(onNarrow);
  useEffect(() => {
    const el = area.current;
    if (!el) return;
    const seen = new ResizeObserver(([e]) => {
      setWidth(e.contentRect.width);
      if (isNarrow(e.contentRect.width)) became();
    });
    seen.observe(el);
    return () => seen.disconnect();
  }, [area]);
  return width;
}

const opposite = (s: Side): Side => (s === 'left' ? 'right' : 'left');
const all = (p: Pane) => ({ from: p.id, tabs: p.tabs.map((t) => t.id), shown: p.active });
const HINT = 'Drag or click to move this tab bar; ← or → docks it on that side, ↑ floats it';

type Place = Side | 'float';
const MOVES: { to: Place; label: string; icon: ReactNode }[] = [
  { to: 'left', label: 'Dock left', icon: <PanelLeft size={14} /> },
  { to: 'right', label: 'Dock right', icon: <PanelRight size={14} /> },
  { to: 'float', label: 'Float', icon: <AppWindow size={14} /> },
];

/** The handle's menu: Close, then where the tab bar can go from `at` (its dock's side, or floating). */
function barMenu(at: Place, narrow: boolean, go: (to: Place) => void, close: () => void): ReactNode {
  const moves = MOVES.filter((m) => m.to !== at && !(narrow && m.to !== 'right'));
  return (
    <>
      <MenuItem icon={<X size={14} />} onClick={close}>
        Close
      </MenuItem>
      {moves.length > 0 && <MenuSeparator />}
      {moves.map((m) => (
        <MenuItem key={m.to} icon={m.icon} onClick={() => go(m.to)}>
          {m.label}
        </MenuItem>
      ))}
    </>
  );
}

/** A floating tab bar's pin docks it on the right, where it stays as the founder walks; a docked one's lets it float again. */
function PinButton({ at, go }: { at: Place; go: (to: Place) => void }) {
  const docked = at !== 'float';
  return (
    <IconButton label={docked ? 'Unpin' : 'Pin to the side'} onClick={() => go(docked ? 'float' : 'right')}>
      {docked ? <PinOff size={14} /> : <Pin size={14} />}
    </IconButton>
  );
}

type SetWindows = (next: Windows | ((v: Windows) => Windows)) => void;

const townKeys = createStore(false);
/** Whether one of the town's tab bars has the keys: the app's own tab bars leave them to it. */
export const useTownKeys = townKeys.useValue;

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
  const [want, setWant] = useState<string | null>(null);
  // In its tab, the town's tab bars take the keys only while that tab's pane has them.
  const keys = useContext(PaneFocused);
  const focus = (want && paneShowing(kept(w), want)?.id) || focusIn(w, chosen);
  const held = keys ? focus : '';
  useEffect(() => {
    townKeys.set(!!held);
    return () => townKeys.set(false);
  }, [held]);
  const setFocus = (pane: string) => {
    setChosen(pane);
    setWant(null);
  };
  const area = useRef<HTMLDivElement>(null);
  // On a phone's width nothing floats: what floated goes into the sheet under the picture.
  const width = useWidth(area, () => setW(sheetOf));
  const narrow = isNarrow(width);
  // Where the town was last pressed, as a share of its width: a window opened by that press goes to the other side.
  const pressed = useRef(0);
  // A dock's share while its divider is dragged; it stays where it is let go.
  const [drag, setDrag] = useState<{ side: Side; share: number } | null>(null);
  // On a phone's width the right dock is a sheet under the picture (sheetOf puts everything there), never under half the height.
  const raw = (side: Side) => (!w.docks[side] ? 0 : drag?.side === side ? drag.share : w.stops[side]);
  const shareOf = (side: Side) => (narrow ? Math.max(0.5, raw('right')) : sharesOf(raw('left'), raw('right'))[side]);
  // The docks' shares beside the floats: none on a phone's width, where nothing floats.
  const docks = {
    left: !narrow && w.docks.left ? shareOf('left') : 0,
    right: !narrow && w.docks.right ? shareOf('right') : 0,
  };
  const act = (a: WindowAction) => {
    const asked = a.type === 'tree' ? a.action : a;
    // Bringing something up is a step Back returns from, as on the main screen; moving and resizing windows is not.
    if (a.type === 'show' || STEPS.has(asked.type as Action['type'])) stepTown();
    setW((v) => reduceWindows(v, a));
    // The keys follow what is brought up, and a tab picked by key keeps them in its pane.
    if (asked.type === 'show' || asked.type === 'open') setWant(asked.opens);
    if (asked.type === 'select') setFocus(asked.pane);
  };
  const rect = () => area.current?.getBoundingClientRect() ?? new DOMRect(0, 0, 1, 1);
  const boundsOf = (except?: string) => boundsIn(rect().width, docks, w.floats, except);
  /** Where a new floating tab bar opens: away from what was clicked, beside the ones open already. */
  const spot = () => {
    const { lo, hi, taken } = boundsOf();
    const full = rect().width;
    return clearLeft(spotAway(pressed.current, FLOAT_W / full, w.floats.length) * full, FLOAT_W, taken, lo, hi) / full;
  };
  /** Opens a tab: in the tab bar with the keys, else in a new floating one (on a phone's width, the dock). */
  const open = (opens: string, title: string) =>
    narrow
      ? act({ type: 'show', opens, title, pane: sideOf(w, focus) ? focus : undefined })
      : act({ type: 'show', opens, title, pane: focus, at: spot() });
  // What opens from outside a tab bar while the town covers the app (the status row's bell) opens here, not behind it.
  useOpensOver((opens) => open(opens, labelOf(opens)), useTownFull());
  /** The box on screen of a float let go at `at`, its handle under the pointer if there is room, beside the other floats but the one
   *  named `except` (the float a tab bar's last tabs leave). */
  const floatBox = (at: At, except?: string) => {
    const r = rect();
    const { lo, hi, taken } = boundsOf(except);
    const wide = Math.min(FLOAT_W, hi - lo);
    const left = r.left + clearLeft(at.x - r.left - wide / 2, wide, taken, lo, hi);
    return { left, top: r.top + GAP, width: wide, height: r.height - 2 * GAP };
  };
  /** Where `what` goes, let go on the picture: its left or right edge docks it there, anywhere else floats it at the pointer. */
  const onScene = (what: Moving, zone: PaneDrop['zone'], at: At) => {
    if (narrow) return act({ type: 'dock', what, side: 'right' });
    if (zone === 'left' || zone === 'right') return act({ type: 'dock', what, side: zone });
    // A float whose every tab moves closes, so it is no window to keep clear of.
    const left =
      'from' in what ? w.floats.find((f) => panes(f.root).every((p) => p.tabs.every((t) => what.tabs.includes(t.id)))) : undefined;
    act({ type: 'float', what, x: (floatBox(at, left?.id).left - rect().left) / rect().width });
  };
  /** The handle of tab bar `pane` let go: `moved` is a float's own move, kept when it lands on nothing that takes it. */
  const placed = (pane: Pane, drop: PaneDrop | null, at: At, moved?: () => void) => {
    if (drop && 'place' in drop) return drop.zone === 'center' && moved ? moved() : onScene(all(pane), drop.zone, at);
    if (!drop || drop.pane === pane.id) return moved?.();
    const to = drop.zone === 'center' ? { pane: drop.pane } : { pane: drop.pane, edge: drop.zone };
    act({ type: 'tree', action: { type: 'move', from: pane.id, tab: pane.active, tabs: all(pane).tabs, to } });
  };
  /** Tab bar `pane` sent to a side's dock or to float, by key or by its handle's menu. */
  const send = (pane: Pane) => (to: Place) => {
    if (to !== 'float') act({ type: 'dock', what: all(pane), side: narrow ? 'right' : to });
    else if (!narrow) act({ type: 'float', what: all(pane), x: spot() });
  };
  const keyed = (pane: Pane) => (k: string) => send(pane)(k === 'ArrowLeft' ? 'left' : k === 'ArrowRight' ? 'right' : 'float');
  const close = (pane: Pane) => () =>
    pane.tabs.forEach((t) => act({ type: 'tree', action: { type: 'closeTab', pane: pane.id, tab: t.id } }));
  const gripOf = (pane: Pane, at: Place, moved?: () => void) => ({
    onDrop: (drop: PaneDrop | null, to: At) => placed(pane, drop, to, moved),
    onKey: keyed(pane),
    hint: HINT,
    floatBox,
    menu: barMenu(at, narrow, send(pane), close(pane)),
    extra: narrow ? undefined : <PinButton at={at} go={send(pane)} />,
  });
  const dockGrip: Grip = (pane) => gripOf(pane, sideOf(w, pane.id) ?? 'right');
  const tree = (a: Action) => act({ type: 'tree', action: a });
  // A tab or a link dragged onto the picture: docked on the edge it is let go at, else a new tab bar floating there, outlined while held.
  const sceneDrop = useDropTarget({
    accepts: isTabDrag,
    onOver: (e) => {
      const z = sideAt(e, e.currentTarget as HTMLElement);
      if (z === 'center') showBox(floatBox({ x: e.clientX, y: e.clientY }));
      else showZone(e.currentTarget as HTMLElement, z);
    },
    onDrop: (e: DragEvent) => {
      const d = readTabDrag(e);
      if (!d) return;
      const what: Moving =
        'move' in d
          ? { from: d.move.pane, tabs: d.move.tabs ?? [d.move.tab], shown: d.move.tab }
          : { opens: d.open.opens, title: labelOf(d.open.opens) };
      onScene(what, sideAt(e, e.currentTarget as HTMLElement), { x: e.clientX, y: e.clientY });
    },
  });
  const [size, across] = narrow ? ['height', 'width'] : ['width', 'height'];
  const dock = (side: Side) => {
    const root = w.docks[side];
    if (!root || (narrow && side === 'left')) return null;
    return (
      <motion.div
        key={side}
        data-no-walk
        // A docked bar is there at once, at its width.
        initial={false}
        animate={{ [size]: `${shareOf(side) * 100}%`, [across]: '100%', opacity: 1 }}
        exit={{ [size]: 0, opacity: 0 }}
        transition={drag?.side === side ? { duration: 0 } : spring}
        className="flex min-h-0 min-w-0 shrink-0 overflow-hidden"
      >
        <Workspace
          root={root}
          agent={null}
          focus={focus}
          onFocus={setFocus}
          dispatch={tree}
          reopenClosed={() => {}}
          quiet={!holds(root, held)}
          grip={dockGrip}
          iconFor={iconFor}
        />
      </motion.div>
    );
  };
  const divider = (side: Side) => {
    if (!w.docks[side] || (narrow && side === 'left')) return null;
    const other = narrow || !w.docks[opposite(side)] ? 0 : shareOf(opposite(side));
    const toward = side === 'left' ? 1 : -1;
    return (
      <Splitter
        axis={narrow ? 'y' : 'x'}
        container={area}
        percent={shareOf(side) * 100}
        onMove={(o, all) => setDrag({ side, share: Math.min(DOCKS_MOST - other, Math.max(0.05, side === 'left' ? o / all : 1 - o / all)) })}
        onStep={(d) => act({ type: 'stop', side, stop: Math.min(DOCKS_MOST - other, stepRatio(w.stops[side], (d * toward) as -1 | 1)) })}
        onDragging={(on) => {
          if (on || drag?.side !== side) return;
          act(drag.share < CLOSES ? { type: 'closeDock', side } : { type: 'stop', side, stop: drag.share });
          setDrag(null);
        }}
        label="Resize the windows"
      />
    );
  };
  const pin = (opens: string, title: string) => {
    const right = w.docks.right && panes(w.docks.right)[0];
    if (narrow || paneShowing(kept(w), opens)) return open(opens, title);
    if (right) return act({ type: 'show', opens, title, pane: right.id });
    act({ type: 'dock', what: { opens, title }, side: 'right' });
  };
  const shown: Shown = {
    show: open,
    pin,
    shows: (opens) => !!paneShowing(kept(w), opens),
    keeps: (opens) => holdsOpen(kept(w), opens),
    narrow,
    // At the picture's right edge, left of any float there.
    near: (opens, title) => {
      const { lo, hi, taken } = boundsOf(nearFloat(w)?.id);
      const full = rect().width;
      act({ type: 'near', opens, title, x: full > 0 ? clearLeft(hi - FLOAT_W, FLOAT_W, taken, lo, hi) / full : 0 });
    },
    nearShows: (() => {
      const root = nearFloat(w)?.root;
      const pane = root && panes(root)[0];
      return pane?.tabs.find((t) => t.id === pane.active)?.opens ?? null;
    })(),
  };
  return (
    <TownShown.Provider value={shown}>
      <div
        ref={area}
        {...{ [DROP_AREA]: '' }}
        onPointerDownCapture={(e) => {
          const r = rect();
          pressed.current = (e.clientX - r.left) / r.width;
        }}
        className={`relative flex min-h-0 min-w-0 flex-1 ${narrow ? 'flex-col' : ''}`}
      >
        <AnimatePresence initial={false}>{dock('left')}</AnimatePresence>
        {divider('left')}
        <div {...{ [PANE_PLACE]: SCENE }} className="relative flex min-h-0 min-w-0 flex-1" {...sceneDrop.handlers}>
          {children}
        </div>
        {divider('right')}
        <AnimatePresence initial={false}>{dock('right')}</AnimatePresence>
        <AnimatePresence>
          {w.floats.map((f) => (
            <FloatWindow
              key={f.id}
              float={f}
              area={rect}
              bounds={() => boundsOf(f.id)}
              docks={docks}
              focus={focus}
              held={held}
              onFocus={(pane) => {
                setFocus(pane);
                act({ type: 'raise', float: f.id });
              }}
              dispatch={tree}
              iconFor={iconFor}
              grip={(pane, moved) => gripOf(pane, 'float', moved)}
              onPlaced={(x, wide) => {
                const { lo, hi, taken } = boundsOf(f.id);
                const full = rect().width;
                act({ type: 'placeFloat', float: f.id, x: clearLeft(x * full, wide, taken, lo, hi) / full, w: wide });
              }}
            />
          ))}
        </AnimatePresence>
      </div>
    </TownShown.Provider>
  );
}
