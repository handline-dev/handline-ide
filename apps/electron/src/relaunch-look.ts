// How the window looked when an update or a follow-main restart quit the app, so the relaunched app comes back that way: a window that
// was closed, hidden or minimized does not open, one behind other apps shows without taking focus, and only one in front comes to the
// front. The frame and the display are window.json's (window-state.ts); this file holds the look for one start only.
import fs from 'node:fs';
import path from 'node:path';

export type Look = 'front' | 'behind' | 'hidden';
/** The look, and whether the dock icon showed (it does not while an app opened at login keeps to the tray). */
export type Kept = { look: Look; dock: boolean };

/** A relaunch that has not started by then failed; a later start is a person's, which opens the window as usual. */
const FRESH_MS = 10 * 60_000;
const LOOKS: readonly Look[] = ['front', 'behind', 'hidden'];

/** A full-screen window not in front counts as hidden: going full screen again would switch the person to its Space. */
export function lookOf({
  window: w,
  appHidden,
}: {
  window: { minimized: boolean; focused: boolean; fullScreen: boolean } | null;
  appHidden: boolean;
}): Look {
  if (!w || appHidden || w.minimized) return 'hidden';
  if (w.focused) return 'front';
  return w.fullScreen ? 'hidden' : 'behind';
}

export function keepLook(file: string, kept: Kept, now: number): void {
  try {
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, JSON.stringify({ ...kept, at: now }));
  } catch {
    /* the relaunched app then opens its window as at any start */
  }
}

/** The kept look, once: the file goes either way, and one that is unreadable or stale is null. */
export function takeLook(file: string, now: number): Kept | null {
  let raw: string;
  try {
    raw = fs.readFileSync(file, 'utf8');
  } catch {
    return null;
  }
  try {
    fs.rmSync(file, { force: true });
    const k = JSON.parse(raw) as { look?: unknown; dock?: unknown; at?: unknown };
    if (!LOOKS.includes(k.look as Look) || typeof k.dock !== 'boolean' || typeof k.at !== 'number') return null;
    if (now - k.at > FRESH_MS || k.at > now) return null;
    return { look: k.look as Look, dock: k.dock };
  } catch {
    return null;
  }
}
