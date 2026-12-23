// The board the window's page shows: this Mac's own daemon, or once its home joined a cluster, that cluster's master as the home last
// found it, with the device token the join kept (own.ts gives it to the page).
import os from 'node:os';
import type { BrowserWindow } from 'electron';
import { joinedOf } from '#src/joined.ts';
import { masterUrl } from '#src/mode.ts';

/** The page's address on a daemon, for a window: the main window also asks for the screen the last run showed. */
export const pageUrl = (base: string, background: boolean, route: () => string) => (daemon: string, window: string) =>
  `${base}?daemon=${encodeURIComponent(daemon)}&window=${window}${background || window !== 'main' ? '' : route()}`;

/** The daemon the window's page is on, from its address. */
const shown = (w: BrowserWindow) => URL.parse(w.webContents.getURL())?.searchParams.get('daemon');

/** `own` is the own daemon's address for the page; `url` the page's address for a daemon's. */
export function pageBoard(o: { home: string; own: string; url: (daemon: string, window: string) => string }) {
  let on = '';
  const now = () => {
    const j = joinedOf(os.homedir(), o.home);
    return j ? masterUrl(j.master) : o.own;
  };
  /** The page loads itself again as its daemon comes back, on the board it had. That takes this load's place, and loadURL still resolves:
   * where the page ended up says whether to load it again. */
  const go = async (id: string, w: BrowserWindow, tries = 3): Promise<void> => {
    const to = on;
    await w.loadURL(o.url(to, id)).catch(() => undefined);
    if (w.isDestroyed() || on !== to || shown(w) === to) return;
    if (tries > 1) await go(id, w, tries - 1);
  };
  return {
    load: (w: BrowserWindow, window = 'main') => w.loadURL(o.url((on = now()), window)),
    /** The own home joined or left a cluster, or the master it obeys moved: an open page loads again on its board; whether it did. */
    follow: (windows: [id: string, w: BrowserWindow][]): boolean => {
      if (now() === on) return false;
      on = now();
      const live = windows.filter(([, w]) => !w.isDestroyed());
      for (const [id, w] of live) void go(id, w);
      return live.length > 0;
    },
  };
}
