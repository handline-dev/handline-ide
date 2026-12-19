// relaunch-look.ts in Electron terms: each relaunch keeps the window's look, and the next start takes it.
import path from 'node:path';
import { app, type BrowserWindow } from 'electron';
import { keepLook, lookOf, takeLook, type Kept } from '#src/relaunch-look.ts';

const file = () => path.join(app.getPath('userData'), 'relaunch-window.json');
let window: () => BrowserWindow | null = () => null;
let background = false;

/** Called just before a relaunch quits the app. */
export function keepWindowLook(): void {
  if (background) return;
  const w = window();
  const live = w && !w.isDestroyed() ? { minimized: w.isMinimized(), focused: w.isFocused(), fullScreen: w.isFullScreen() } : null;
  keepLook(
    file(),
    { look: lookOf({ window: live, appHidden: app.isHidden?.() ?? false }), dock: app.dock?.isVisible() ?? true },
    Date.now(),
  );
}

/** The look a relaunch kept (null for any other start, and for a background run, which shows no window and keeps no look), and the window the next
 * relaunch reads it of. */
export function relaunchedLook(o: { background: boolean; window: () => BrowserWindow | null }): Kept | null {
  window = o.window;
  background = o.background;
  return o.background ? null : takeLook(file(), Date.now());
}

/** How each new window shows: the first after a relaunch from behind other apps without taking the focus, any other in front. */
export function showings(kept: Kept | null, show: () => void, w: () => BrowserWindow | null): () => () => void {
  let quiet = kept?.look === 'behind';
  return () => {
    const q = quiet;
    quiet = false;
    return q ? () => w()?.showInactive() : show;
  };
}
