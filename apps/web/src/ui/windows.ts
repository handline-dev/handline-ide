// The windows the keys move between: every pane of the IDE and of the town, the nearby window, and window 0 (the IDE's sidebar, or the
// town's picture). Each marks its element with WINDOW; the one with the keys is the one holding the focus, else the one marked focused.
import { isShortcut } from '@handline/app-core/shared';
import { covered } from '#src/ui/layers.tsx';
import { typing, useKeydown } from '#src/ui/shortcut.ts';

export const WINDOW = 'data-window';
/** The value of WINDOW on the sidebar and the town's picture. */
export const HOME = '0';
/** Marks the window that has the keys while nothing in it holds the focus. */
export const FOCUSED = 'data-window-focused';
/** Marks the field a window is typed in, or what is drawn around it: a chat's box, a terminal, a web page (the address while it has
 *  none), a device's screen the person holds (another's is not taken by passing). Not a terminal inside a card, nor a task's box: the
 *  task's letter keys act once its window has the keys. */
export const TYPED = 'data-window-typed';
const TYPED_IN = `:is(input, textarea)[${TYPED}]:not(:disabled), [${TYPED}] textarea:not(:disabled)`;

const seen = (el: HTMLElement) => el.getClientRects().length > 0 && el.checkVisibility({ visibilityProperty: true });

/** The windows on screen: window 0 first when there is one, then the others left to right, top to bottom. */
export function windowsOnScreen(): HTMLElement[] {
  const all = [...document.querySelectorAll<HTMLElement>(`[${WINDOW}]`)].filter(seen);
  const home = all.find((el) => el.getAttribute(WINDOW) === HOME);
  const rest = all
    .filter((el) => el !== home)
    .map((el) => ({ el, r: el.getBoundingClientRect() }))
    .sort((a, b) => a.r.left - b.r.left || a.r.top - b.r.top)
    .map((x) => x.el);
  return home ? [home, ...rest] : rest;
}

/** The window's number for its key: 0 for the sidebar or the picture, then 1 on. */
export function numberOf(el: HTMLElement): number {
  const all = windowsOnScreen();
  const home = all[0]?.getAttribute(WINDOW) === HOME;
  const at = all.indexOf(el);
  return at < 0 ? -1 : home ? at : at + 1;
}

/** The window with the keys. */
export function keyWindow(): HTMLElement | null {
  const active = document.activeElement;
  const holding = active instanceof HTMLElement ? active.closest<HTMLElement>(`[${WINDOW}]`) : null;
  return holding ?? document.querySelector<HTMLElement>(`[${FOCUSED}]`);
}

/** Call it as something opens; what it answers gives the focus back as that closes (a Base UI popup's finalFocus): over Settings or a
 *  dialog, to what had it there; else to the text field that had it, or the window it opened from, whose letter keys then act; from the
 *  sidebar, to the focused pane. The library's own return misses where a field of the popup takes the focus as it mounts. */
export function focusBack(): () => false {
  const held = document.activeElement instanceof HTMLElement && document.activeElement !== document.body ? document.activeElement : null;
  const over = covered();
  // From no window and no menu of one, the town's picture has the keys (its walk), not the window beside it.
  const loose = !held?.closest(`[${WINDOW}], [role="menu"], [role="listbox"], [role="dialog"]`);
  const picture = document.querySelector<HTMLElement>(`[${WINDOW}="${HOME}"][tabindex]`);
  const home = loose && picture ? picture : held?.closest<HTMLElement>(`[${WINDOW}][tabindex]`);
  return () => {
    // Focused here, not by the library, which would take the window's first button in its place.
    queueMicrotask(() => {
      // Gone with what closed, the focus is on the page's body; anywhere else, something took it meanwhile (a chat opened, a dialog).
      if (document.activeElement && document.activeElement !== document.body) return;
      const from = [over || typing(held) ? held : null, over ? null : home].find((el) => el?.isConnected);
      const to = from ?? (covered() ? null : document.querySelector<HTMLElement>(`[${FOCUSED}]`));
      to?.focus({ preventScroll: true });
    });
    return false;
  };
}

/** Gives the keys to a window: to the field it is typed in, else to itself when it can hold the focus (a task, a list, the town's
 *  picture), else to its first control (the sidebar). A pane taking the focus tells its place that it has the keys. */
export function take(el: HTMLElement | undefined) {
  if (!el) return;
  const field = [...el.querySelectorAll<HTMLElement>(TYPED_IN)].find(seen);
  const first = el.hasAttribute('tabindex') ? null : el.querySelector<HTMLElement>('[tabindex="0"], button, a[href]');
  (field ?? first ?? el).focus({ preventScroll: !!field });
}

const SIDES = { left: [-1, 0], right: [1, 0], up: [0, -1], down: [0, 1] } as const;
type Side = keyof typeof SIDES;

/** The nearest window lying wholly on `side` of `from`. */
function beside(from: HTMLElement, side: Side): HTMLElement | undefined {
  const a = from.getBoundingClientRect();
  const [dx, dy] = SIDES[side];
  const past = (b: DOMRect) =>
    dx > 0 ? b.left >= a.right - 4 : dx < 0 ? b.right <= a.left + 4 : dy > 0 ? b.top >= a.bottom - 4 : b.bottom <= a.top + 4;
  const centre = (r: DOMRect) => [r.left + r.width / 2, r.top + r.height / 2];
  const [ax, ay] = centre(a);
  return windowsOnScreen()
    .filter((el) => el !== from && past(el.getBoundingClientRect()))
    .map((el) => {
      const [bx, by] = centre(el.getBoundingClientRect());
      return { el, d: Math.hypot(bx - ax, by - ay) };
    })
    .sort((x, y) => x.d - y.d)[0]?.el;
}

const NUMBERS = [0, 1, 2, 3, 4, 5, 6, 7, 8, 9] as const;

/** Option-Cmd with an arrow moves the keys to the window that way, with a digit to window N. Mounted once, where the app is drawn. */
export function useWindowKeys() {
  useKeydown(
    (e) => {
      const side = (Object.keys(SIDES) as Side[]).find((s) => isShortcut(`window.${s}`, e));
      const n = NUMBERS.find((k) => isShortcut(`window.${k}`, e));
      if ((side === undefined && n === undefined) || covered()) return;
      e.preventDefault();
      e.stopPropagation();
      const from = keyWindow();
      if (side) take(from ? beside(from, side) : windowsOnScreen()[0]);
      else take(windowsOnScreen().find((el) => numberOf(el) === n));
    },
    { capture: true },
  );
}
