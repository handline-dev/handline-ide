// Every message the shell sends an app window's page rides one MessagePort the page's preload gave (page.ts), never
// webContents.send: once a frame has taken a shared texture (a web tab's frames, web-paint/), Electron drops every later
// webContents.send and postMessage to it, while a MessagePort keeps working.
import type { IpcMain } from 'electron';
import { CHANNELS, fromWindow } from '#src/bridge.ts';

/** The part of a WebContents this needs. */
export interface PortPage {
  id: number;
  isDestroyed(): boolean;
  once(event: 'destroyed', f: () => void): unknown;
}

/** The part of a MessagePortMain this needs. */
export interface Port {
  postMessage(message: unknown): void;
  start(): void;
  close(): void;
  once(event: 'close', f: () => void): unknown;
}

export type PortMessage = { channel: string; args: unknown[] };

/** Messages kept for a page with no port yet (loading, or reloading): beyond this an older one on the same channel goes, else the
 * oldest. */
export const WAITING_MAX = 200;

type Held = { port: Port | null; waiting: PortMessage[] };

export class PagePorts {
  private held = new Map<number, Held>();

  /** The page's preload gave its port: a page loaded anew gives a new one, which takes the place of the last. What was sent while
   * it had none goes first. */
  took(page: PortPage, port: Port): void {
    if (page.isDestroyed()) return port.close();
    const h = this.hold(page);
    const old = h.port;
    h.port = port;
    old?.close();
    // The page's end goes with its document: until the next document gives one, messages wait.
    port.once('close', () => {
      if (h.port === port) h.port = null;
    });
    port.start();
    for (const m of h.waiting.splice(0)) port.postMessage(m);
  }

  /** Sends the page `channel` with `args`, as webContents.send did; a page with no port yet gets it with its port. */
  send(page: PortPage | null | undefined, channel: string, ...args: unknown[]): void {
    if (!page || page.isDestroyed()) return;
    const h = this.hold(page);
    const m = { channel, args };
    if (h.port) return h.port.postMessage(m);
    h.waiting.push(m);
    if (h.waiting.length <= WAITING_MAX) return;
    const same = h.waiting.findIndex((w) => w.channel === channel);
    h.waiting.splice(same < h.waiting.length - 1 ? same : 0, 1);
  }

  private hold(page: PortPage): Held {
    const had = this.held.get(page.id);
    if (had) return had;
    const h: Held = { port: null, waiting: [] };
    this.held.set(page.id, h);
    page.once('destroyed', () => {
      h.port?.close();
      if (this.held.get(page.id) === h) this.held.delete(page.id);
    });
    return h;
  }
}

/** The app's one set of page ports. */
export const pagePorts = new PagePorts();

/** Sends an app window's page a message (what webContents.send did). */
export function toPage(page: PortPage | null | undefined, channel: string, ...args: unknown[]): void {
  pagePorts.send(page, channel, ...args);
}

const serving = new WeakSet<object>();

/** Takes each page's port from its preload: only the top frame of a page on the app's origin gives one. Served once per `ipc`. */
export function servePorts(ipc: Pick<IpcMain, 'on'>, origin: string, ports: PagePorts = pagePorts): void {
  if (serving.has(ipc)) return;
  serving.add(ipc);
  ipc.on(CHANNELS.port, (e) => {
    const port = e.ports[0];
    if (!port) return;
    if (e.senderFrame !== e.sender.mainFrame || !fromWindow(e, origin)) return port.close();
    ports.took(e.sender, port);
  });
}
