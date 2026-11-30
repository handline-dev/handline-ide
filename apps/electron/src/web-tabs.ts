// The app window's web tabs, told to the daemon so an agent can drive one: each tab's address, title and the endpoint its page is
// served on (web-endpoint.ts). The endpoint's token goes to the daemon only, which keeps it in memory; it is logged nowhere.
import { randomUUID } from 'node:crypto';
import type { Fail } from '@handline/app-core';
import { fromWindow, type Sender } from '#src/bridge.ts';
import type { EndpointPage } from '#src/web-endpoint.ts';

type PageEvent = 'destroyed' | 'did-navigate' | 'did-navigate-in-page' | 'page-title-updated';
/** The part of a web tab's page this follows. */
export interface TabPage extends EndpointPage {
  hostWebContents: unknown;
  getType(): string;
  on(event: PageEvent, listener: () => void): unknown;
  removeListener(event: PageEvent, listener: () => void): unknown;
}
export interface WebTabsDeps {
  page(id: number): TabPage | null | undefined;
  endpoints: { serve(page: TabPage): Promise<string>; drop(page: TabPage): void };
  /** A write on the daemon; a failure is dropped: the next change or connect tells it again. */
  call(method: 'webtab.set' | 'webtab.drop', params: Record<string, unknown>): Promise<unknown>;
}
type Caller = Sender & { sender: unknown };
type Held = { page: TabPage; endpoint: string; off: () => void };

const bad = (message: string): Fail<'bad_request'> => ({ ok: false, code: 'bad_request', message });

export class WebTabs {
  private tabs = new Map<string, Held>();
  /** Each tab's latest word from the window: a show waiting on its endpoint is dropped if a later word came meanwhile. */
  private said = new Map<string, { word: number; page: TabPage | null }>();
  private words = 0;
  private origin: string;
  private d: WebTabsDeps;
  constructor(origin: string, d: WebTabsDeps) {
    this.origin = origin;
    this.d = d;
  }

  /** The app window says which page shows a tab, or (id null) that the tab is gone. */
  async show(e: Caller, arg: unknown): Promise<{ ok: true } | Fail<'bad_request'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    const { tab, id } = (arg ?? {}) as { tab?: unknown; id?: unknown };
    if (typeof tab !== 'string' || !tab) return bad('tab is a name');
    if (id === null) {
      this.said.delete(tab);
      this.drop(tab);
      return { ok: true };
    }
    if (typeof id !== 'number' || !Number.isInteger(id)) return bad('id is a number or null');
    const page = this.d.page(id);
    if (!page || !page.hostWebContents || page.hostWebContents !== e.sender || page.getType() !== 'webview')
      return bad('not a page of this window');
    const word = ++this.words;
    this.said.set(tab, { word, page });
    if (this.tabs.get(tab)?.page === page) return { ok: true };
    this.drop(tab);
    const endpoint = await this.d.endpoints.serve(page);
    const latest = this.said.get(tab);
    if (latest?.word !== word || page.isDestroyed()) {
      const kept = latest?.page === page || [...this.tabs.values()].some((h) => h.page === page);
      if (!kept || page.isDestroyed()) this.d.endpoints.drop(page);
      return { ok: true };
    }
    const tell = () => this.tell(tab);
    const gone = () => {
      this.said.delete(tab);
      this.drop(tab);
    };
    const events: PageEvent[] = ['did-navigate', 'did-navigate-in-page', 'page-title-updated'];
    for (const ev of events) page.on(ev, tell);
    page.on('destroyed', gone);
    const off = () => {
      if (page.isDestroyed()) return;
      for (const ev of events) page.removeListener(ev, tell);
      page.removeListener('destroyed', gone);
    };
    this.tabs.set(tab, { page, endpoint, off });
    this.tell(tab);
    return { ok: true };
  }

  /** Tells the daemon every tab again: on each connect, a restarted daemon knowing none. */
  tellAll(): void {
    for (const tab of this.tabs.keys()) this.tell(tab);
  }

  private tell(tab: string): void {
    const h = this.tabs.get(tab);
    if (!h || h.page.isDestroyed()) return;
    const params = { tab, url: h.page.getURL(), title: h.page.getTitle(), endpoint: h.endpoint, request_id: randomUUID() };
    void this.d.call('webtab.set', params).catch(() => undefined);
  }

  private drop(tab: string): void {
    const h = this.tabs.get(tab);
    if (!h) return;
    this.tabs.delete(tab);
    h.off();
    this.d.endpoints.drop(h.page);
    void this.d.call('webtab.drop', { tab, request_id: randomUUID() }).catch(() => undefined);
  }
}
