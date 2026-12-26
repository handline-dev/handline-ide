// What a town window's tab bar does (Windows.tsx): its handle carries it to the place on the half it is let go on, or onto another tab bar;
// by a side of the town (or thrown to it) it hides its window, at the top (or thrown up) it fills the room with the other window hidden, on the other window it swaps the two, and a filled window let
// go on itself is back at its width. Its menu closes, moves, swaps, hides or fills (Fill); its first tab bar has the Fill button.
import { ArrowLeftRight, ChevronLeft, ChevronRight, Maximize2, Minimize2, PanelLeftClose, PanelRightClose, X } from 'lucide-react';
import { useEffect, useEffectEvent, useState, type ReactNode, type RefObject } from 'react';
import { Workspace, type Dispatch, type Grip, type IconFor } from '#src/Workspace.tsx';
import type { At, PaneDrop, Widen } from '#src/layout/paneGrip.tsx';
import { showBox, showSwap } from '#src/ui/dnd.tsx';
import { canStep, holds, panes, type Pane } from '#src/layout/tree.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { MenuItem, MenuSeparator } from '#src/ui/Menu.tsx';
import {
  other,
  reduceWindows,
  sideOf,
  type Moving,
  type Side,
  type Win,
  type WindowAction,
  type Windows,
  unfilled,
} from '#src/town/windows.ts';

/** Narrower than this, the town is a phone's: the right window is a sheet under the picture. */
const PHONE = 640;
/** Not yet laid out (a width of none) is not narrow: the left window would join the sheet for good. */
const isNarrow = (width: number) => width > 0 && width < PHONE;

/** The town's width in px and whether it is a phone's; `onNarrow` is called while it is. */
export function useWidth(area: RefObject<HTMLDivElement | null>, onNarrow: () => void) {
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
  return { width, narrow: isNarrow(width) };
}

const HINT = 'Move the tab bar (← →)';
const all = (p: Pane): Moving => ({ from: p.id, tabs: p.tabs.map((t) => t.id), shown: p.active });
/** How near the town's side, in px, the grip let go hides its window there. */
const HIDE_ZONE = 48;
/** How fast, in px a millisecond, the grip let go throws its window, wherever it is let go: sideways it hides at that side, up it fills
 *  the room. */
const THROW = 1.5;
/** How fast, in px a millisecond, a throw up has to be: a quick flick up is slower than one aside, and it drifts sideways as the hand swings. */
const THROW_UP = 0.8;
/** How far below the town's top, in px, a tab bar or tab let go gives its window all the room: above the windows' own tab bars. */
const FILL_ZONE = 8;
/** Whether `at` is in the town's top strip, clear of the sides' hide zones: let go there, a window gets all the room. */
export const atTop = (at: At, town: DOMRect) =>
  at.y < town.top + FILL_ZONE && at.x >= town.left + HIDE_ZONE && at.x <= town.right - HIDE_ZONE;
const SWAP: WindowAction = { type: 'swap' };

type Box = { left: number; top: number; width: number; height: number };
/** What the grip of a window at `side` does let go: hides the window at a side, gives it all the room, or swaps the two; null: as a tab
 *  bar's grip does. */
type Aim = { hide: Side } | { fill: true } | { swap: true } | null;

export function aimOf({
  w,
  side,
  at,
  drop,
  town,
  halfOf,
  speed,
}: {
  w: Windows;
  side: Side;
  at: At;
  drop: PaneDrop | null;
  town: DOMRect;
  halfOf: (x: number) => Side;
  /** How fast it is let go: thrown out past its own side, it hides there; thrown up, it fills the room. */
  speed?: At;
}): Aim {
  // Thrown toward the other side it is carried there, not hidden there: a quick drag across is a move, and the throw is for the way out.
  const flung = speed && thrownTo(speed);
  const thrown = flung === other(side) ? null : flung;
  // Up is also the way to a pane above: let go on one, a tab bar goes there.
  if (thrown === 'up') {
    if (!drop || !('pane' in drop)) return { fill: true };
  } else if (thrown) return { hide: thrown };
  if (atTop(at, town)) return { fill: true };
  if (at.y >= town.top && at.y <= town.bottom) {
    if (at.x < town.left + HIDE_ZONE) return { hide: 'left' };
    if (at.x > town.right - HIDE_ZONE) return { hide: 'right' };
  }
  const there = other(side);
  if (!w[there] || w.fill === side) return null;
  if (drop && 'pane' in drop) return !drop.bar && drop.zone === 'center' && sideOf(w, drop.pane) === there ? { swap: true } : null;
  return drop && halfOf(at.x) === there ? { swap: true } : null;
}

/** Whether a grip let go at `speed` is thrown up. */
export const thrownUp = (speed: At) => thrownTo(speed) === 'up';

/** Where a grip let go at `speed` throws its window: fast enough and mostly one way, sideways or up; null: it is let go where it is. */
function thrownTo(speed: At): Side | 'up' | null {
  const [across, down] = [Math.abs(speed.x), Math.abs(speed.y)];
  if (across >= THROW && across > 2 * down) return speed.x < 0 ? 'left' : 'right';
  if (speed.y <= -THROW_UP && down >= across) return 'up';
  return null;
}

/** The grip of each tab bar in the town's windows. `place` sends tabs to a side's place; `boxOf` is a place's box on screen, `boxIn` the
 *  box of the window at a side as `w` draws it, `town` the town's box and `halfOf` the half of the town a screen x is on. */
export function useWindowGrip({
  w,
  narrow,
  act,
  place,
  boxOf,
  boxIn,
  town,
  lift,
  carry,
  move,
  halfOf,
  widen,
}: {
  w: Windows;
  narrow: boolean;
  act: (a: WindowAction) => void;
  place: (what: Moving, side: Side) => void;
  boxOf: (side: Side) => Box;
  boxIn: (w: Windows, side: Side) => Box;
  town: () => DOMRect;
  /** The window at a side is the one carried: it slides over the other. */
  lift: (side: Side) => void;
  /** The window at a side is being carried by its grip, or none is. */
  carry: (side: Side | null) => void;
  /** The window carried is this far from where its grip was pressed. */
  move: (by: At) => void;
  halfOf: (x: number) => Side;
  widen: Widen;
}): Grip {
  return (pane) => {
    const side = sideOf(w, pane.id) ?? 'right';
    const full = w.fill === side;
    const first = !!w[side] && panes(w[side].root)[0].id === pane.id;
    const both = !!w[other(side)];
    const alone = !!w[side] && panes(w[side].root).length === 1;
    const close = () => act({ type: 'closeTabs', pane: pane.id, tabs: pane.tabs.map((t) => t.id) });
    const sizeIt = () => act({ type: 'fill', side: full ? null : side });
    const swap = () => {
      lift(side);
      act(SWAP);
    };
    // A window of several tab bars is carried whole, as a swap carries it; one tab bar alone is placed.
    const moveTo = (to: Side) => (to !== side && (both || !alone) ? swap() : place(all(pane), to));
    // The window hides at the side it is let go by: carried to the other side first, as a swap carries it.
    const hideAt = (to: Side) => {
      if (to !== side) swap();
      act({ type: 'hide', side: to });
    };
    const hiddenAt = (to: Side): WindowAction[] => [...(to === side ? [] : [SWAP]), { type: 'hide', side: to }];
    const aim = (at: At, drop: PaneDrop | null, speed?: At) => (narrow ? null : aimOf({ w, side, at, drop, town: town(), halfOf, speed }));
    // A window that fills the room, let go anywhere but on another pane, is back at its width.
    const restores = (a: Aim, drop: PaneDrop | null) => full && !a && (!drop || !('pane' in drop) || drop.pane === pane.id);
    const showAim = (at: At, drop: PaneDrop | null) => {
      const a = aim(at, drop);
      if (restores(a, drop)) {
        const own = unfilled(w);
        showBox(boxIn(own, side));
        return true;
      }
      if (a && 'fill' in a) {
        const filled = reduceWindows(w, { type: 'top', side });
        showBox(boxIn(filled, side));
      }
      if (a && 'hide' in a) {
        const hid = hiddenAt(a.hide).reduce(reduceWindows, w);
        showBox(boxIn(hid, a.hide));
      }
      if (a && 'swap' in a) {
        const swapped = reduceWindows(w, SWAP);
        const [to, from] = [boxIn(swapped, other(side)), boxIn(swapped, side)];
        showSwap(to, from);
      }
      return !!a;
    };
    const onDrop = (drop: PaneDrop | null, at: At, speed: At) => {
      const a = aim(at, drop, speed);
      if (restores(a, drop)) return sizeIt();
      if (a && 'fill' in a) return act({ type: 'top', side });
      if (a) return 'hide' in a ? hideAt(a.hide) : swap();
      if (!drop) return;
      if (!alone) return 'place' in drop && halfOf(at.x) !== side ? swap() : undefined;
      // A window carried whole to the empty other place slides there, as a swap carries it.
      if ('place' in drop && alone && !both && halfOf(at.x) !== side) return swap();
      if ('place' in drop) return place(all(pane), halfOf(at.x));
      if (drop.pane === pane.id) return;
      const to = drop.zone === 'center' ? { pane: drop.pane } : { pane: drop.pane, edge: drop.zone };
      act({ type: 'tree', action: { type: 'move', from: pane.id, tab: pane.active, tabs: pane.tabs.map((t) => t.id), to } });
    };
    const menu: ReactNode = (
      <>
        <MenuItem icon={<X size={14} />} onClick={close}>
          Close
        </MenuItem>
        {!narrow && (
          <>
            <MenuSeparator />
            <MenuItem icon={<ArrowLeftRight size={14} />} onClick={() => moveTo(other(side))}>
              {both ? 'Swap sides' : side === 'left' ? 'Move right' : 'Move left'}
            </MenuItem>
            <MenuItem
              icon={side === 'left' ? <PanelLeftClose size={14} /> : <PanelRightClose size={14} />}
              onClick={() => act({ type: 'hide', side })}
            >
              Hide
            </MenuItem>
            <MenuItem icon={full ? <Minimize2 size={14} /> : <Maximize2 size={14} />} onClick={sizeIt}>
              {full ? 'Restore' : 'Fill'}
            </MenuItem>
          </>
        )}
      </>
    );
    return {
      onDrop,
      onKey: (k) => k !== 'ArrowUp' && moveTo(k === 'ArrowLeft' ? 'left' : 'right'),
      hint: HINT,
      floatBox: (at: At) => boxOf(narrow ? 'right' : halfOf(at.x)),
      aim: showAim,
      onCarry: (carried) => carry(carried && !narrow ? side : null),
      // Only the first tab bar has a handle: it carries the whole window, however many tab bars it has.
      handle: first,
      onMove: narrow ? undefined : move,
      menu,
      splits: false,
      widen,
      extra: (
        <>
          <TabSteps pane={pane} act={act} />
          {first && !narrow && (
            <IconButton label={full ? 'Restore' : 'Fill'} onClick={sizeIt}>
              {full ? <Minimize2 size={14} /> : <Maximize2 size={14} />}
            </IconButton>
          )}
        </>
      ),
    };
  };
}

/** Back and Forward through the pages of the tab the pane shows, there only while it has one to go to. */
function TabSteps({ pane, act }: { pane: Pane; act: (a: WindowAction) => void }) {
  const tab = pane.tabs.find((t) => t.id === pane.active);
  const [back, forward] = [canStep(tab, -1), canStep(tab, 1)];
  if (!tab || (!back && !forward)) return null;
  const step = (by: -1 | 1) => act({ type: 'tree', action: { type: 'step', pane: pane.id, tab: tab.id, by } });
  return (
    <span className="app-no-drag flex items-center">
      <IconButton label="Back" disabled={!back} onClick={() => step(-1)}>
        <ChevronLeft size={14} />
      </IconButton>
      <IconButton label="Forward" disabled={!forward} onClick={() => step(1)}>
        <ChevronRight size={14} />
      </IconButton>
    </span>
  );
}

/** The right window on a phone's width: a sheet under the picture, half the town's height. */
export function SheetWindow(props: {
  win: Win;
  focus: string;
  onFocus: (pane: string) => void;
  dispatch: Dispatch;
  reopen: () => void;
  iconFor: IconFor;
  grip: Grip;
}) {
  const { win, focus } = props;
  return (
    <div data-no-walk className="flex h-1/2 min-h-0 min-w-0 shrink-0 overflow-hidden border-t border-border">
      <Workspace
        root={win.root}
        agent={null}
        focus={focus}
        onFocus={props.onFocus}
        dispatch={props.dispatch}
        reopenClosed={props.reopen}
        quiet={!holds(win.root, focus)}
        iconFor={props.iconFor}
        grip={props.grip}
      />
    </div>
  );
}
