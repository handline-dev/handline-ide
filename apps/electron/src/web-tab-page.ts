// What a web tab's page is to the shell, and what the shell's web tabs need of the rest of the app (web-tabs.ts).
import type { ShellWebTabNotice } from '@handline/app-core/shared';
import type { WebSocket } from 'ws';
import type { Clip } from '#src/devtools-input.ts';
import type { EndpointPage } from '#src/web-endpoint.ts';
import type { View, ViewBy } from '#src/web-size.ts';
import type { HoldPage } from '#src/web-hold.ts';
import type { WatchPage } from '#src/web-watch.ts';

export type PageEvent =
  'destroyed' | 'did-navigate' | 'did-navigate-in-page' | 'page-title-updated' | 'did-start-loading' | 'did-stop-loading';
/** The part of a web tab's page this follows. */
export interface TabPage extends EndpointPage, HoldPage, WatchPage {
  readonly id: number;
  isDestroyed(): boolean;
  isLoading(): boolean;
  on(event: PageEvent, listener: () => void): unknown;
  on(event: 'before-input-event' | 'before-mouse-event' | 'input-event', listener: (e: unknown, input: { type: string }) => void): unknown;
  removeListener(event: PageEvent, listener: () => void): unknown;
  removeListener(
    event: 'before-input-event' | 'before-mouse-event' | 'input-event',
    listener: (e: unknown, input: { type: string }) => void,
  ): unknown;
}
type Method =
  'webtab.set' | 'webtab.drop' | 'webtab.serve' | 'webtab.held' | 'webtab.continue' | 'webtab.frame' | 'webtab.passkey' | 'webtab.here';
export interface WebTabsDeps {
  /** A web tab's page by its id; nothing for any other page. */
  page(id: number): TabPage | null | undefined;
  /** The app window page that shows the page now. */
  host(page: TabPage): unknown;
  endpoints: {
    serve(page: TabPage): Promise<string>;
    drop(page: TabPage): void;
    acting(page: { id: number }): boolean;
    personActed(page: { id: number }): void;
    /** Gives the page a socket dialled to the master (webtab_dial); false when it is not served or has its connection already. */
    join(page: TabPage, ws: WebSocket): boolean;
  };
  /** Opens the master's door for a page's socket an agent opened there (webtab_dial's dial id). */
  dial(id: string): Promise<WebSocket>;
  /** The node of the master this connection reaches, '' before its hello: an agent's localhost is there. */
  node(): string;
  /** Whether the page is in the session `url` loads in for an agent on `node`: that machine's for a loopback address, else this
   * Mac's own. */
  inSession(page: TabPage, url: string, node: string): Promise<boolean>;
  /** Whether `node` of this Mac's own cluster is another machine. */
  away(node: string): boolean;
  /** The machine the page's localhost is on, null for this Mac, as the window said it. */
  told(page: TabPage, on: On | null): void;
  /** A write on the daemon. */
  call(method: Method, params: Record<string, unknown>): Promise<unknown>;
  /** Hands a daemon notice on to the app window (it opens, closes and marks its tabs). */
  forward(notice: ShellWebTabNotice): void;
  /** The page that shows a tab now, or null once the tab has none. */
  shown?(tab: string, page: TabPage | null): void;
  /** A device's view of the tab: laid out at it (by: held by the device, or the page opened at it), or (null) back to the size it had. */
  view?(tab: string, view: View | null, by: ViewBy): void;
  /** Device pixels per unit of the page's input: the scale factor of the display its window is on. */
  scale(page: TabPage): number;
  clip: Clip;
}
export type On = { cluster: string; node: string };
export const isOn = (v: unknown): v is On => {
  const on = (v ?? {}) as { cluster?: unknown; node?: unknown };
  return typeof on.cluster === 'string' && typeof on.node === 'string';
};
