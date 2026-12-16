// What a town window's tab bar does (Windows.tsx): its handle carries it to the place on the half it is let go on, or onto another tab
// bar; its menu closes it, moves it to the other place or gives it all the room (Fill); its first tab bar has the Fill button.
import { ArrowLeftRight, Maximize2, Minimize2, X } from 'lucide-react';
import { useEffect, useEffectEvent, useState, type ReactNode, type RefObject } from 'react';
import { Workspace, type Dispatch, type Grip, type IconFor } from '#src/Workspace.tsx';
import type { At, Widen } from '#src/layout/paneGrip.tsx';
import { holds, panes, type Pane } from '#src/layout/tree.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { MenuItem, MenuSeparator } from '#src/ui/Menu.tsx';
import { other, sideOf, type Moving, type Side, type Win, type WindowAction, type Windows } from '#src/town/windows.ts';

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

type Box = { left: number; top: number; width: number; height: number };

/** The grip of each tab bar in the town's windows. `place` sends tabs to a side's place; `boxOf` is a place's box on screen and
 *  `halfOf` the half of the town a screen x is on. */
export function useWindowGrip({
  w,
  narrow,
  act,
  place,
  boxOf,
  halfOf,
  widen,
}: {
  w: Windows;
  narrow: boolean;
  act: (a: WindowAction) => void;
  place: (what: Moving, side: Side) => void;
  boxOf: (side: Side) => Box;
  halfOf: (x: number) => Side;
  widen: Widen;
}): Grip {
  return (pane) => {
    const side = sideOf(w, pane.id) ?? 'right';
    const full = w.fill === side;
    const first = w[side] && panes(w[side].root)[0].id === pane.id;
    const close = () => act({ type: 'closeTabs', pane: pane.id, tabs: pane.tabs.map((t) => t.id) });
    const sizeIt = () => act({ type: 'fill', side: full ? null : side });
    const onDrop = (drop: Parameters<ReturnType<Grip>['onDrop']>[0], at: At) => {
      if (!drop) return;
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
            <MenuItem icon={<ArrowLeftRight size={14} />} onClick={() => place(all(pane), other(side))}>
              {side === 'left' ? 'Move right' : 'Move left'}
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
      onKey: (k) => k !== 'ArrowUp' && place(all(pane), k === 'ArrowLeft' ? 'left' : 'right'),
      hint: HINT,
      floatBox: (at: At) => boxOf(narrow ? 'right' : halfOf(at.x)),
      menu,
      splits: false,
      widen,
      extra:
        first && !narrow ? (
          <IconButton label={full ? 'Restore' : 'Fill'} onClick={sizeIt}>
            {full ? <Minimize2 size={14} /> : <Maximize2 size={14} />}
          </IconButton>
        ) : undefined,
    };
  };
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
