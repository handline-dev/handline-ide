// The app window's calls on web tabs drawn from offscreen pages, checked, and each page's words sent to the window showing it. Any
// app window may show any tab (a move is another window showing it); a reload keeps a window's tabs, a close ends those it showed last.
import type { WebPaintNotice } from '#src/web-paint/types.ts';
import { bad, fromWindow, type Reply, type Sender } from '#src/bridge.ts';
import { showable } from '#src/web-address.ts';
import { inputOf, type WebPaintInput } from '#src/web-paint/input.ts';
import type { PaintPage, PaintTabs, Shower } from '#src/web-paint/tabs.ts';

/** An app window's page. */
export interface PaintWindow extends Shower {
  isDestroyed(): boolean;
  on(event: 'destroyed' | 'did-navigate', f: () => void): unknown;
}

/** A tab's page, as made: what drives it. */
export interface TabCtl {
  page: PaintPage;
  input(e: WebPaintInput): void;
  state(): Extract<WebPaintNotice, { kind: 'state' }>;
  go(to: 'back' | 'forward' | 'reload' | 'stop'): void;
  load(url: string): void;
}

export interface PaintCallsDeps<S extends PaintWindow> {
  /** Makes the tab's offscreen page, sized for `from`'s display, in `partition`. */
  make(tab: string, o: { url: string; width: number; height: number; partition: string; from: S }): TabCtl;
  /** The partition a page asked for, when it may load in it. */
  partition(asked: string | undefined): string | null;
  tell(to: S, n: WebPaintNotice): void;
}

export const MAX_TAB = 128;
export const MAX_SIDE = 8192;
const GO = ['back', 'forward', 'reload', 'stop'];
const isSide = (v: unknown): v is number => Number.isInteger(v) && (v as number) > 0 && (v as number) <= MAX_SIDE;
const isTab = (v: unknown): v is string => typeof v === 'string' && v.length > 0 && v.length <= MAX_TAB;

export class PaintCalls<S extends PaintWindow> {
  private ctls = new Map<string, TabCtl>();
  /** The window that showed each tab last. */
  private homes = new Map<string, number>();
  private watched = new Set<number>();
  private origin: string;
  private tabs: PaintTabs<S>;
  private d: PaintCallsDeps<S>;
  constructor(origin: string, tabs: PaintTabs<S>, d: PaintCallsDeps<S>) {
    this.origin = origin;
    this.tabs = tabs;
    this.d = d;
  }

  act(e: Sender & { sender: S }, arg: unknown): Reply {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    const a = (arg ?? {}) as Record<string, unknown>;
    const { tab } = a;
    if (!isTab(tab)) return bad('tab is a name');
    if (a.act === 'open') return this.open(e.sender, tab, a);
    const ctl = this.ctls.get(tab);
    if (!ctl) return bad('no such tab');
    switch (a.act) {
      case 'show':
        return this.show(e.sender, tab, ctl);
      case 'hide':
        this.tabs.hide(tab, e.sender);
        return { ok: true };
      case 'size':
        if (!isSide(a.width) || !isSide(a.height)) return bad(`width and height are whole numbers up to ${MAX_SIDE}`);
        this.tabs.resize(tab, a.width, a.height);
        return { ok: true };
      case 'go':
        if (!GO.includes(a.to as string)) return bad('to is back, forward, reload or stop');
        ctl.go(a.to as 'back');
        return { ok: true };
      case 'load':
        if (typeof a.url !== 'string' || !showable(a.url)) return bad('url is an http(s) address');
        ctl.load(a.url);
        return { ok: true };
      case 'close':
        this.close(tab);
        return { ok: true };
      default:
        return bad('act is open, show, hide, size, go, load or close');
    }
  }

  /** One input event for a tab the calling window shows; anything else is dropped. */
  input(e: Sender & { sender: S }, tab: unknown, ev: unknown): void {
    if (!fromWindow(e, this.origin) || !isTab(tab) || this.tabs.shower(tab)?.id !== e.sender.id) return;
    const given = inputOf(ev);
    if (given) this.ctls.get(tab)?.input(given);
  }

  /** What the tab's page says, for the window that shows it. */
  said(tab: string, n: WebPaintNotice): void {
    const to = this.tabs.shower(tab);
    if (to && !to.isDestroyed()) this.d.tell(to, n);
  }

  /** The tab's page ended by itself (it crashed or was closed): the window that shows it is told. `ctl` is that page's: a page closed
   * before says nothing of a new tab of the same name. */
  ended(tab: string, why: string, ctl: TabCtl): void {
    if (this.ctls.get(tab) !== ctl) return;
    this.said(tab, { kind: 'gone', tab, why });
    this.close(tab);
  }

  /** An open of a tab that is there shows it here, its page kept: a window loaded anew finds its tabs as they were. */
  private open(from: S, tab: string, a: Record<string, unknown>): Reply {
    const had = this.ctls.get(tab);
    if (had) return this.show(from, tab, had);
    const { url, width, height } = a;
    if (typeof url !== 'string' || !(url === 'about:blank' || showable(url))) return bad('url is an http(s) address');
    if (!isSide(width) || !isSide(height)) return bad(`width and height are whole numbers up to ${MAX_SIDE}`);
    if (a.partition !== undefined && typeof a.partition !== 'string') return bad('partition is a name');
    const partition = this.d.partition(a.partition);
    if (!partition) return bad('not a partition a web tab may load in');
    const ctl = this.d.make(tab, { url, width, height, partition, from });
    this.ctls.set(tab, ctl);
    this.tabs.add(tab, ctl.page);
    return this.show(from, tab, ctl);
  }

  private show(to: S, tab: string, ctl: TabCtl): Reply {
    this.watch(to);
    this.homes.set(tab, to.id);
    this.tabs.show(tab, to);
    this.d.tell(to, ctl.state());
    return { ok: true };
  }

  private close(tab: string): void {
    this.ctls.delete(tab);
    this.homes.delete(tab);
    this.tabs.close(tab);
  }

  /** A window that loads anew shows none of its tabs until it shows them again; a window that closes closes the tabs it showed last
   * (none of its pages runs on with nobody to see it). */
  private watch(to: S): void {
    if (this.watched.has(to.id)) return;
    this.watched.add(to.id);
    to.on('did-navigate', () => this.tabs.gone(to));
    to.on('destroyed', () => {
      this.watched.delete(to.id);
      this.tabs.gone(to);
      for (const [tab, home] of [...this.homes]) if (home === to.id) this.close(tab);
    });
  }
}
