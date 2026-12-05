import type { BrowserWindow } from 'electron';
import type { WebAct } from '#src/web-chrome.ts';

/** The act of a macOS trackpad swipe (three fingers, as System Settings' "Swipe between pages" allows), as Safari's. */
export function gestureAct(g: string): Extract<WebAct, 'back' | 'forward'> | null {
  if (g === 'left') return 'back';
  if (g === 'right') return 'forward';
  return null;
}

/** Swipes go where the menu's Back and Forward go: the page last pressed, else the app's own history. */
export function followGestures(win: BrowserWindow, web: (act: WebAct, how: { byKey: boolean }) => void): void {
  const go = (g: string) => {
    const act = gestureAct(g);
    if (act) web(act, { byKey: false });
  };
  win.on('swipe', (_e, direction) => go(direction));
}
