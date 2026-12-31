import { covered, useLayer } from '#src/ui/layers.tsx';
import { PreviewCard as P } from '@base-ui/react/preview-card';
import {
  cloneElement,
  createContext,
  useContext,
  useEffect,
  useId,
  useRef,
  useState,
  type MouseEvent,
  type ReactElement,
  type ReactNode,
  type RefObject,
} from 'react';
import { closesOnLeave } from '#src/ui/leave.ts';
import { floatingSurface } from '#src/ui/Popover.tsx';

/** Closes the hover card it is called in: a row that hands on to something of its own (a modal). */
export const CloseCard = createContext<() => void>(() => {});
export const useCloseCard = () => useContext(CloseCard);

/** A panel open while the pointer rests on `trigger` or the panel, usable like a menu. A trigger's click is its own; with `pin`, a click
 *  keeps the panel open until a click outside or Escape; without, a click closes it. With `off` it never opens, so the trigger keeps its place in the tree.
 *  With `over` it stands over that bar, as wide as it, its content reaching the edges. */
export function HoverCard({
  trigger,
  children,
  align = 'start',
  pin = false,
  off = false,
  side = 'top',
  over,
}: {
  trigger: ReactElement<{ onClick?: (e: MouseEvent) => void; 'data-pin'?: string }>;
  children: ReactNode;
  align?: 'start' | 'center' | 'end';
  pin?: boolean;
  off?: boolean;
  side?: 'top' | 'right';
  over?: RefObject<HTMLElement | null>;
}) {
  const [hovered, setHovered] = useState(false);
  const [pinned, setPinned] = useState(false);
  const popup = useRef<HTMLDivElement>(null);
  // A row folding in a card over a bar can take the card from under the pointer, so a press in it pins it.
  const pinInside = pin && over ? () => setPinned(true) : undefined;
  const id = useId();
  useEffect(() => {
    if (!pinned) return;
    const outside = (e: PointerEvent) => {
      // The trigger's own click toggles it; anything else outside the panel closes it.
      const at = e.target as Element;
      if (!popup.current?.contains(at) && !at.closest(`[data-pin="${id}"]`)) setPinned(false);
    };
    // After the click that pinned it, so that click is not taken as outside.
    const t = setTimeout(() => document.addEventListener('pointerdown', outside));
    return () => {
      clearTimeout(t);
      document.removeEventListener('pointerdown', outside);
    };
  }, [pinned, id]);
  useLayer({ close: () => setPinned(false), on: pinned });
  const close = () => {
    setPinned(false);
    setHovered(false);
  };
  const shown = pin
    ? cloneElement(trigger, {
        'data-pin': id,
        onClick: (e: MouseEvent) => {
          trigger.props.onClick?.(e);
          setPinned(!pinned);
        },
      })
    : // A click acts on the trigger (opens a chat), so the card it covered goes; it opens again on the next rest.
      cloneElement(trigger, {
        onClick: (e: MouseEvent) => {
          trigger.props.onClick?.(e);
          setHovered(false);
        },
      });
  return (
    <P.Root open={!off && (hovered || pinned)} onOpenChange={(next) => setHovered(next && !covered())}>
      <P.Trigger render={shown} delay={300} closeDelay={150} />
      <P.Portal>
        <P.Positioner anchor={over} side={side} align={align} sideOffset={6} collisionPadding={8} className="z-50">
          <P.Popup
            ref={popup}
            onClick={pinInside}
            {...closesOnLeave(close)}
            className={`${floatingSurface} ${over ? 'w-(--anchor-width) overflow-hidden' : 'min-w-48 p-1'}`}
          >
            <CloseCard.Provider value={close}>{children}</CloseCard.Provider>
          </P.Popup>
        </P.Positioner>
      </P.Portal>
    </P.Root>
  );
}
