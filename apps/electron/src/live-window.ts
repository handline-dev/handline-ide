import { CHANNELS } from '#src/bridge.ts';
import { toPage, type PortPage } from '#src/page-port/main.ts';

/** The part of a BrowserWindow these helpers read. */
export interface Window {
  isDestroyed(): boolean;
  webContents: PortPage;
}

/** The window while it lives: a closed BrowserWindow throws on any read, so every reader asks here first. */
export function liveOf<W extends Window>(w: W | null): W | null {
  return w && !w.isDestroyed() ? w : null;
}

/** Opens the window (a new one when it was closed), then sends its page to the screen, if one is named. */
export async function openTo<W extends Window>(
  open: () => Promise<void>,
  live: () => W | null,
  nav: { screen: string; id: string; event: string } | null,
): Promise<void> {
  await open();
  if (nav) toPage(live()?.webContents, CHANNELS.navigate, nav);
}

/** Sends the window's page a message, while the window lives. */
export function tellLive(w: Window | null, channel: string, ...args: unknown[]): void {
  toPage(liveOf(w)?.webContents, channel, ...args);
}
