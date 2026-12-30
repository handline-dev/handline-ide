// shareLink (ShellApi): the macOS share menu for one link, opened over the window that asked, at a place in its page.
import type { IpcMainInvokeEvent, WebContents } from 'electron';
import { bad, CHANNELS, fromWindow, type Reply, type Sender } from '#src/bridge.ts';

type Caller = Sender & { sender: WebContents };

const MAX_URL = 4096;
/** A join link is handline://; a web address is the other thing a person hands on. */
const SHARED = new Set(['handline:', 'https:', 'http:']);

export interface ShareDeps {
  /** Opens the menu over the window of `contents`, at a place in that window. */
  show(contents: WebContents, url: string, at: { x: number; y: number }): void;
}

const shared = (v: unknown): v is string => {
  if (typeof v !== 'string' || v.length > MAX_URL) return false;
  try {
    return SHARED.has(new URL(v).protocol);
  } catch {
    return false;
  }
};

export class Share {
  private origin: string;
  private d: ShareDeps;
  constructor(origin: string, d: ShareDeps) {
    this.origin = origin;
    this.d = d;
  }
  /** `at` is in the page's CSS pixels, which the page's zoom scales into the window's. */
  link(e: Caller, arg: unknown): Reply {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    const { url, at } = (arg ?? {}) as { url?: unknown; at?: { x?: unknown; y?: unknown } };
    const x = at?.x;
    const y = at?.y;
    if (!shared(url) || !Number.isFinite(x) || !Number.isFinite(y)) return bad('shareLink takes a link and at: { x, y } in the page');
    const zoom = e.sender.getZoomFactor();
    this.d.show(e.sender, url, { x: Math.round((x as number) * zoom), y: Math.round((y as number) * zoom) });
    return { ok: true };
  }
}

/** Serves the channel on Electron's ipcMain. */
export function serveShare(
  ipc: { handle(channel: string, f: (e: IpcMainInvokeEvent, arg: unknown) => unknown): void },
  origin: string,
  deps: ShareDeps,
): void {
  const share = new Share(origin, deps);
  ipc.handle(CHANNELS.shareLink, (e, arg) => share.link(e, arg));
}
