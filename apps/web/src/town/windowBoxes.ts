// Where on screen a window will be drawn, for the outline shown while something is carried over the town (Windows.tsx).
import type { RefObject } from 'react';
import { carriedTabs } from '#src/ui/dnd.tsx';
import type { Size } from '#src/layout/tree.ts';
import { EDGE, GAP, placedWidth, widthsIn, type Moving, type Side, type Windows } from '#src/town/windows.ts';

/** `area`: the town's element. */
export function useWindowBoxes({ area, width, w, min }: { area: RefObject<HTMLElement | null>; width: number; w: Windows; min: Size }) {
  const rect = () => area.current?.getBoundingClientRect() ?? new DOMRect(0, 0, 1, 1);
  /** The box on screen of the window at `side` once what is carried is let go there. */
  const boxOf = (side: Side) => {
    const r = rect();
    const tabs = carriedTabs();
    const what: Moving = tabs ? { from: tabs.pane, tabs: tabs.tabs ?? [tabs.tab], shown: tabs.tab } : { opens: 'new', title: '' };
    const wide = placedWidth({ width, w, min, side, what });
    return { left: side === 'left' ? r.left + GAP : r.right - GAP - wide, top: r.top + GAP, width: wide, height: r.height - 2 * GAP };
  };
  /** The box on screen of the window at `side` as `state` draws it: a hidden one's edge in view. */
  const boxIn = (state: Windows, side: Side) => {
    const r = rect();
    const wide = state[side]?.hidden ? EDGE : widthsIn(width, state, min)[side];
    const gap = state[side]?.hidden ? 0 : GAP;
    return { left: side === 'left' ? r.left + gap : r.right - gap - wide, top: r.top + GAP, width: wide, height: r.height - 2 * GAP };
  };
  return { rect, boxOf, boxIn };
}
