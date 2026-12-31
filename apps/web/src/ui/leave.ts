// A press inside a floating panel that goes elsewhere (a tab, a page, Settings, a link out) closes the panel, so it does not stay over
// what it opened. The panel says it is pressed; the ways of going say they are going.
import type { KeyboardEvent, MouseEvent } from 'react';

const pressed = new Set<() => void>();

/** Called by each way out of what is on screen: closes the panels whose press this is. One that opens on its own closes nothing. */
export function leaving() {
  for (const close of pressed) close();
}

/** The props of a panel's content that `close` closes on leaving. Capture, so a row that stops its own click is still heard, and a
 * panel inside this one counts as a press in it. */
export function closesOnLeave(close: () => void) {
  const press = (e: MouseEvent | KeyboardEvent) => {
    // A right click asks for a menu, it goes nowhere.
    if ('button' in e && e.button === 2) return;
    pressed.add(close);
    setTimeout(() => pressed.delete(close));
    // A link out goes by itself; closing waits for it to have gone.
    if (e.type !== 'keydown' && (e.target as Element).closest('a[target="_blank"]')) setTimeout(close);
  };
  return { onClickCapture: press, onAuxClickCapture: press, onKeyDownCapture: press };
}
