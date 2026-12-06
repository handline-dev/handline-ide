// Where what is drawn over an office's picture goes, from the office's newest drawing (office.ts): React renders it once per layout, and
// passing each place the camera stops at moves it here, outside React renders, in the same task as the room's lean resets.
import { createContext, use, useEffectEvent, useLayoutEffect, type RefObject } from 'react';
import type { Drawn, Office } from '#src/town/office.ts';
import type { Box } from '#src/town/people.ts';

/** The office being shown, for what is placed over it. */
export const OfficeNow = createContext<Office | null>(null);

/** The office being shown; null outside one. */
export const useOfficeNow = () => use(OfficeNow);

/** `put` run with the office's newest drawing after each render and each time a new one arrives. */
export function useNewest(office: Office | null, put: (drawn: Drawn) => void) {
  const write = useEffectEvent(put);
  useLayoutEffect(() => {
    const d = office?.shown();
    if (d) write(d);
  });
  useLayoutEffect(() => {
    if (!office) return;
    return office.subscribe(() => {
      const d = office.shown();
      if (d) write(d);
    });
  }, [office]);
}

/** Where a key goes: an SVG element is moved to (x, y); an HTML one also takes the box's size, `scale` page pixels to a picture pixel. */
export type Spot = { x: number; y: number } | Box;

/** Each element under `root` marked `data-at` moved where `spotsOf` puts its key in the office's newest drawing; one with no spot there
 *  is hidden. */
export function useSpots(root: RefObject<Element | null>, spotsOf: (drawn: Drawn) => Map<string, Spot>, scale = 1) {
  const office = useOfficeNow();
  useNewest(office, (drawn) => {
    const el = root.current;
    if (!el) return;
    const spots = spotsOf(drawn);
    for (const item of el.querySelectorAll<HTMLElement | SVGElement>('[data-at]')) {
      const spot = spots.get(item.dataset.at ?? '');
      item.style.display = spot ? '' : 'none';
      if (spot) place(item, spot, scale);
    }
  });
}

function place(item: HTMLElement | SVGElement, spot: Spot, scale: number) {
  if (item instanceof SVGElement) return item.setAttribute('transform', `translate(${spot.x} ${spot.y})`);
  const { style } = item;
  style.left = `${spot.x * scale}px`;
  style.top = `${spot.y * scale}px`;
  if ('w' in spot) {
    style.width = `${spot.w * scale}px`;
    style.height = `${spot.h * scale}px`;
  }
}
