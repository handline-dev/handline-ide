// The board the window's page shows: this Mac's own daemon, or once its home joined a cluster, that cluster's master as the home last
// found it, with the device token the join kept (own.ts gives it to the page).
import os from 'node:os';
import type { BrowserWindow } from 'electron';
import { joinedOf } from '#src/joined.ts';
import { masterUrl } from '#src/mode.ts';

/** `own` is the own daemon's address for the page; `url` the page's address for a daemon's. */
export function pageBoard(o: { home: string; own: string; url: (daemon: string) => string }) {
  let on = '';
  const now = () => {
    const j = joinedOf(os.homedir(), o.home);
    return j ? masterUrl(j.master) : o.own;
  };
  return {
    load: (w: BrowserWindow) => w.loadURL(o.url((on = now()))),
    /** The own home joined or left a cluster, or the master it obeys moved: an open page loads again on its board; whether it did. */
    follow: (w: BrowserWindow | null): boolean => {
      if (!w || w.isDestroyed() || now() === on) return false;
      void w.loadURL(o.url((on = now())));
      return true;
    },
  };
}
