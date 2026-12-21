// The app window's calls on web tabs drawn from offscreen pages, checked, and each page's words sent to the window showing it. Any
// app window may show any tab (a move is another window showing it); a reload keeps a window's tabs, a close ends those it showed last.
// The window says where it draws each page and whether its keys go there, so a press or a key there is told apart from its own.
import type { PageAct, WebPaintNotice } from '#src/web-paint/types.ts';
import { bad, fromWindow, type Reply, type Sender } from '#src/bridge.ts';
import { showable } from '#src/web-address.ts';
import { inputOf, type WebPaintInput } from '#src/web-paint/input.ts';
import type { PaintPage, PaintTabs, Shower } from '#src/web-paint/tabs.ts';

/** An app window's page. */
export interface PaintWindow extends Shower {
  isDestroyed(): boolean;
  on(event: 'destroyed' | 'did-navigate', f: () => void): unknown;
}

/** A tab's page, as made: what drives it. `id` is its webContents id. */
export interface TabCtl {
  id: number;
  page: PaintPage;
  act(a: PageAct): void;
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
  /** A press in `from` where it draws a page fell on something of the app over the page: it was the window's own. */
  covered(from: S): void;
  /** The person composes letters in the page. */
  composed(page: { id: number }): void;
}

export const MAX_TAB = 128;
export const MAX_SIDE = 8192;
export const MAX_FIND = 1024;
const GO = ['back', 'forward', 'reload', 'stop'];
const EDITS = ['copy', 'cut', 'paste', 'selectAll', 'undo', 'redo'];
const ZOOMS = ['in', 'out', 'reset'];
const isSide = (v: unknown): v is number => Number.isInteger(v) && (v as number) > 0 && (v as number) <= MAX_SIDE;
const isTab = (v: unknown): v is string => typeof v === 'string' && v.length > 0 && v.length <= MAX_TAB;
const isAt = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v) && Math.abs(v) <= MAX_SIDE * 4;
type Box = { x: number; y: number; width: number; height: number };
const boxOf = (v: unknown): Box | null | undefined => {
  if (v === null) return null;
  const b = (v ?? {}) as Record<string, unknown>;
  return isAt(b.x) && isAt(b.y) && isAt(b.width) && isAt(b.height) ? { x: b.x, y: b.y, width: b.width, height: b.height } : undefined;
};

/** The page act `a` is, when it is exactly one. */
function pageAct(a: Record<string, unknown>): PageAct | string {
  switch (a.act) {
    case 'find':
      if (typeof a.text !== 'string' || !a.text || a.text.length > MAX_FIND) return `text is 1 to ${MAX_FIND} characters`;
      return { act: 'find', text: a.text, forward: a.forward === true, fresh: a.fresh === true };
    case 'stopFind':
      return { act: 'stopFind' };
    case 'edit':
      return EDITS.includes(a.edit as string) ? { act: 'edit', edit: a.edit as 'copy' } : `edit is ${EDITS.join(', ')}`;
    case 'zoom':
      return ZOOMS.includes(a.to as string) ? { act: 'zoom', to: a.to as 'in' } : 'to is in, out or reset';
    case 'choose':
      if (a.index === null || (Number.isInteger(a.index) && (a.index as number) >= 0))
        return { act: 'choose', index: a.index as number | null };
      return 'index is a whole number or null'; // copy-ok: a refusal for the app's own code
    default:
      return 'act is open, show, hide, size, box, covered, go, load, find, stopFind, edit, zoom, choose or close'; // copy-ok: a refusal for the app's own code
  }
}

type Opened = { ok: true; id: number };

export class PaintCalls<S extends PaintWindow> {
  private ctls = new Map<string, TabCtl>();
  /** The window that showed each tab last: the app window the page is part of, hidden or not. */
  private homes = new Map<string, S>();
  private watched = new Set<number>();
  /** Where each window draws each tab's page (its own CSS pixels, scaled to the window's), and the tab its keys go to. */
  private boxes = new Map<string, { to: number; box: Box }>();
  private focused = new Map<number, string>();
  private origin: string;
  private tabs: PaintTabs<S>;
  private d: PaintCallsDeps<S>;
  constructor(origin: string, tabs: PaintTabs<S>, d: PaintCallsDeps<S>) {
    this.origin = origin;
    this.tabs = tabs;
    this.d = d;
  }

  act(e: Sender & { sender: S }, arg: unknown): Reply | Opened {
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
      case 'box':
        return this.box(e.sender, tab, a);
      case 'covered':
        this.d.covered(e.sender);
        return { ok: true };
      case 'close':
        this.close(tab);
        return { ok: true };
      default: {
        const p = pageAct(a);
        if (typeof p === 'string') return bad(p);
        ctl.act(p);
        return { ok: true };
      }
    }
  }

  /** The id of the page an input event of the window `to` itself is for: a press inside where it draws the page (the window says after
   * when it fell on something over the page: covered), or a key while its keys go there; else null. */
  pageOf(to: S, input: { type: string; x?: number; y?: number }): number | null {
    const id = (tab: string | undefined) => (tab === undefined ? null : (this.ctls.get(tab)?.id ?? null));
    if (!input.type.startsWith('mouse')) return id(this.focused.get(to.id));
    const { x, y } = input;
    if (x === undefined || y === undefined) return null;
    const inside = ({ box: b }: { box: Box }) => x >= b.x && y >= b.y && x < b.x + b.width && y < b.y + b.height;
    return id([...this.boxes].find(([, b]) => b.to === to.id && inside(b))?.[0]);
  }

  private box(to: S, tab: string, a: Record<string, unknown>): Reply {
    const box = boxOf(a.box);
    if (box === undefined) return bad('box is an x, y, width and height, or null');
    if (box) this.boxes.set(tab, { to: to.id, box });
    else if (this.boxes.get(tab)?.to === to.id) this.boxes.delete(tab);
    if (a.focused === true) this.focused.set(to.id, tab);
    else if (this.focused.get(to.id) === tab) this.focused.delete(to.id);
    return { ok: true };
  }

  private unbox(tab: string): void {
    this.boxes.delete(tab);
    for (const [to, t] of [...this.focused]) if (t === tab) this.focused.delete(to);
  }

  /** One input event for a tab the calling window shows; anything else is dropped. */
  input(e: Sender & { sender: S }, tab: unknown, ev: unknown): void {
    if (!fromWindow(e, this.origin) || !isTab(tab) || this.tabs.shower(tab)?.id !== e.sender.id) return;
    const given = inputOf(ev);
    const ctl = this.ctls.get(tab);
    if (!given || !ctl) return;
    if (given.type === 'compose') this.d.composed(ctl); // not its commit, which also comes as the person leaves the page
    ctl.input(given);
  }

  /** The window that showed the tab last, while it is there: a tab hidden behind another stays its. */
  home(tab: string): S | null {
    const to = this.homes.get(tab);
    return to && !to.isDestroyed() ? to : null;
  }

  /** What the tab's page says, for its window: a hidden tab's title and address change too. */
  said(tab: string, n: WebPaintNotice): void {
    const to = this.home(tab);
    if (to) this.d.tell(to, n);
  }

  /** The tab's page ended by itself (it crashed or was closed): the window that shows it is told. `ctl` is that page's: a page closed
   * before says nothing of a new tab of the same name. */
  ended(tab: string, why: string, ctl: TabCtl): void {
    if (this.ctls.get(tab) !== ctl) return;
    this.said(tab, { kind: 'gone', tab, why });
    this.close(tab);
  }

  /** An open of a tab that is there shows it here, its page kept: a window loaded anew finds its tabs as they were. */
  private open(from: S, tab: string, a: Record<string, unknown>): Reply | Opened {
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

  private show(to: S, tab: string, ctl: TabCtl): Opened {
    this.watch(to);
    this.homes.set(tab, to);
    this.tabs.show(tab, to);
    this.d.tell(to, ctl.state());
    return { ok: true, id: ctl.id };
  }

  private close(tab: string): void {
    this.ctls.delete(tab);
    this.homes.delete(tab);
    this.unbox(tab);
    this.tabs.close(tab);
  }

  /** A window that loads anew shows none of its tabs until it shows them again; a window that closes closes the tabs it showed last
   * (none of its pages runs on with nobody to see it). */
  private watch(to: S): void {
    if (this.watched.has(to.id)) return;
    this.watched.add(to.id);
    const forget = () => {
      for (const [tab, b] of [...this.boxes]) if (b.to === to.id) this.boxes.delete(tab);
      this.focused.delete(to.id);
    };
    to.on('did-navigate', () => {
      forget();
      this.tabs.gone(to);
    });
    to.on('destroyed', () => {
      forget();
      this.watched.delete(to.id);
      this.tabs.gone(to);
      for (const [tab, home] of [...this.homes]) if (home.id === to.id) this.close(tab);
    });
  }
}
