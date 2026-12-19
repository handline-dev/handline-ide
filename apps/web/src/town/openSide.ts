// Where a window the town opens goes when nothing names a place: where the last window was closed, while a window there keeps clear of
// the founder and of what was pressed (the person clicked); else the place on the other side from the press.
import { useRef, type PointerEvent, type RefObject } from 'react';
import { clearAt, other, shutBy, type Side, type Span, type WindowAction, type Windows } from '#src/town/windows.ts';

/** What MyLook.tsx marks where the founder stands. */
export const FOUNDER_MARK = 'data-founder';

const spanOf = (box: DOMRect): Span => ({ left: box.left, right: box.right });

/** What a press on `target`, `x` px across, keeps clear of: the person pressed, else the point; nothing for a press in a window or a menu. */
function pressedSpan(target: EventTarget, x: number): Span | null {
  if (!(target instanceof Element) || target.closest('[data-no-walk], [role="menu"]')) return null;
  const person = target.closest('[data-at]');
  return person ? spanOf(person.getBoundingClientRect()) : { left: x, right: x };
}

/** Where the founder is drawn in `area`, while it is anywhere. */
function founderSpan(area: HTMLElement | null): Span | null {
  const box = area?.querySelector(`[${FOUNDER_MARK}]`)?.getBoundingClientRect();
  return box?.width ? spanOf(box) : null;
}

export function useOpenSide(area: RefObject<HTMLElement | null>) {
  const pressed = useRef<{ half: Side; keepClear: Span | null }>({ half: 'left', keepClear: null });
  const lastShut = useRef<Side | null>(null);
  const bounds = () => area.current?.getBoundingClientRect() ?? new DOMRect(0, 0, 1, 1);
  const notePress = (e: PointerEvent<HTMLElement>) => {
    const { left, width } = bounds();
    pressed.current = { half: e.clientX < left + width / 2 ? 'left' : 'right', keepClear: pressedSpan(e.target, e.clientX) };
  };
  const noteAct = (w: Windows, a: WindowAction) => {
    const side = shutBy(w, a);
    if (!side) return;
    lastShut.current = side;
    // The press that closed it is not what the next window keeps clear of (the bell opens one with no press of its own).
    pressed.current = { ...pressed.current, keepClear: null };
  };
  /** The place for a new window, `wide(side)` px wide there. */
  const sideFor = (w: Windows, wide: (side: Side) => number): Side => {
    const away = other(pressed.current.half);
    const side = lastShut.current;
    if (!side || w[side]) return away;
    const spans = [founderSpan(area.current), pressed.current.keepClear].filter((span) => span !== null);
    return clearAt({ town: spanOf(bounds()), side, wide: wide(side), spans }) ? side : away;
  };
  return { notePress, noteAct, sideFor };
}
