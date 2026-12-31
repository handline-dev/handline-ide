import { Popover as P } from '@base-ui/react/popover';
import { useState, type ReactElement, type ReactNode, type RefObject } from 'react';
import { closesOnLeave } from '#src/ui/leave.ts';

type Side = 'top' | 'bottom' | 'left' | 'right';
type Align = 'start' | 'center' | 'end';

/** Every floating panel (popover, menu) has this surface: one look, one elevation, one entry motion. */
export const floatingSurface =
  'rounded-md border border-border bg-bg text-fg shadow-popover outline-none origin-(--transform-origin) transition duration-100 data-[starting-style]:scale-95 data-[starting-style]:opacity-0 data-[ending-style]:scale-95 data-[ending-style]:opacity-0';

/** The point from a floating panel to what opened it, the same on every one that points. */
export function PopoverArrow() {
  // A square turned 45 degrees with the two borders that meet at its tip, which points at what opened the panel.
  return (
    <P.Arrow className="-bottom-1.25 size-2.5 rotate-45 border-r border-b border-border bg-bg data-[side=bottom]:-top-1.25 data-[side=bottom]:border-t data-[side=bottom]:border-r-0 data-[side=bottom]:border-b-0 data-[side=bottom]:border-l data-[side=left]:-right-1.25 data-[side=left]:bottom-auto data-[side=left]:border-t data-[side=left]:border-b-0 data-[side=right]:-left-1.25 data-[side=right]:bottom-auto data-[side=right]:border-r-0 data-[side=right]:border-l" />
  );
}

/** A panel anchored to `trigger`. Opens on click, closes on outside click, Escape or a press in it that goes elsewhere, keeps to the
 *  viewport. */
export function Popover({
  trigger,
  side = 'bottom',
  align = 'start',
  over = false,
  open,
  onOpenChange,
  corner,
  children,
}: {
  trigger: ReactElement;
  side?: Side;
  align?: Align;
  /** Opens above a full-screen layer (the picture viewer), not under it. */
  over?: boolean;
  /** Held by the caller, to close it from inside (a choice made). */
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  /** The bar it opens from: it floats above the bar, inset from the window's edge; its item is tinted while open. */
  corner?: RefObject<HTMLElement | null>;
  children: ReactNode;
}) {
  const [own, setOwn] = useState(false);
  // A caller may only listen (no `open`): the panel then keeps its own state and tells it.
  const change = (next: boolean) => {
    setOwn(next);
    onOpenChange?.(next);
  };
  return (
    <P.Root open={open ?? own} onOpenChange={change}>
      <P.Trigger
        render={trigger}
        className={corner ? '-mx-1 rounded px-1 data-[popup-open]:bg-selected data-[popup-open]:text-fg' : undefined}
      />
      <P.Portal>
        <P.Positioner
          side={side}
          align={align}
          sideOffset={10}
          collisionPadding={8}
          // In the corner it never flips: at page zoom the bar ends a fraction of a pixel past the window, which would flip it to the left.
          collisionAvoidance={corner ? { side: 'none', align: 'shift', fallbackAxisSide: 'none' } : undefined}
          className={over ? 'z-60' : 'z-50'}
        >
          <P.Popup className={`${floatingSurface} text-sm`} {...closesOnLeave(() => change(false))}>
            <div className={`p-3 ${corner ? 'max-h-(--available-height) overflow-y-auto' : ''}`}>{children}</div>
            <PopoverArrow />
          </P.Popup>
        </P.Positioner>
      </P.Portal>
    </P.Root>
  );
}
