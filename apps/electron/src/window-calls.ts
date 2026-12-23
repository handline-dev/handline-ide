// The page's calls on its windows: open one for tabs, move tabs to another, drop a dragged tab, say a tab is gone. The shell is the one
// owner of which window holds which tab (window-tabs.ts); the page only asks, and is told its own view after each change.
import type { Fail } from '@handline/app-core/shared';
import { bad, fromWindow, type Sender } from '#src/bridge.ts';
import { MAIN, tabIdsOf, windowAt, type TabWindows, type WindowView } from '#src/window-tabs.ts';

type Rect = { x: number; y: number; width: number; height: number };
type Point = { x: number; y: number };
type Caller = Sender & { sender: { id: number } };

export interface WindowDeps {
  /** The window whose page has this web contents id, or null. */
  idOf(contents: number): string | null;
  /** Opens the extra window `id`: its top left corner at `at` (a drop's place), else offset from the main window. */
  create(id: string, at: Point | null): void;
  /** Closes the extra window `id` without sending its tabs back (it holds none, or the registry already moved them). */
  discard(id: string): void;
  /** The screen rectangle of each window that is open. */
  bounds(): [id: string, bounds: Rect][];
  /** The registry changed: keep it, and tell each page its view. */
  changed(): void;
  /** Brings a window to the front. */
  focus(id: string): void;
}

export type WindowReply = { ok: true } | Fail<'bad_request'>;
export type DropReply = { ok: true; where: 'stay' | 'opened' | 'moved'; window: string } | Fail<'bad_request'>;

const point = (v: unknown): Point | null => {
  const p = v as Partial<Point> | null;
  return p && typeof p === 'object' && Number.isFinite(p.x) && Number.isFinite(p.y) ? { x: p.x as number, y: p.y as number } : null;
};
const isPlain = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);

export class WindowCalls {
  private origin: string;
  private reg: TabWindows;
  private d: WindowDeps;
  constructor(origin: string, reg: TabWindows, d: WindowDeps) {
    this.origin = origin;
    this.reg = reg;
    this.d = d;
  }

  /** The caller's own view: its id, the tabs it holds (an extra window), the tabs held away from the main window. */
  view(e: Caller): ({ ok: true } & WindowView) | Fail<'bad_request'> {
    const id = this.caller(e);
    return id ? { ok: true, ...this.reg.view(id) } : bad('not from the app window');
  }

  /** A new window for these tabs, at `at` when the page names a screen point; the tabs leave the window that held them. */
  open(e: Caller, arg: unknown): { ok: true; window: string } | Fail<'bad_request'> {
    if (!this.caller(e)) return bad('not from the app window');
    if (!isPlain(arg) || Object.keys(arg).some((k) => k !== 'tabs' && k !== 'at')) return bad('windowOpen takes { tabs, at? }');
    const tabs = tabIdsOf(arg.tabs);
    const at = arg.at === undefined ? null : point(arg.at);
    if (!tabs || (arg.at !== undefined && !at)) return bad('windowOpen takes tabs: up to 200 ids, and at: { x, y } on the screen');
    const { id, emptied } = this.reg.open(tabs);
    this.d.create(id, at);
    this.leave(emptied);
    return { ok: true, window: id };
  }

  /** The tabs go to window `to`: `main` or an extra window's id. */
  move(e: Caller, arg: unknown): WindowReply {
    if (!this.caller(e)) return bad('not from the app window');
    if (!isPlain(arg) || Object.keys(arg).some((k) => k !== 'tabs' && k !== 'to')) return bad('windowMove takes { tabs, to }');
    const tabs = tabIdsOf(arg.tabs);
    if (!tabs || typeof arg.to !== 'string') return bad('windowMove takes tabs: up to 200 ids, and to: a window id');
    const moved = this.reg.move(tabs, arg.to);
    if (!moved) return bad('no such window');
    this.leave(moved.emptied);
    this.d.focus(arg.to);
    return { ok: true };
  }

  /** A tab was dragged out and let go at a screen point: outside every window it opens a new one there; in another window it moves
   * there (that window's page puts it in its strip); in its own window nothing changes. */
  drop(e: Caller, arg: unknown): DropReply {
    const from = this.caller(e);
    if (!from) return bad('not from the app window');
    if (!isPlain(arg) || Object.keys(arg).some((k) => k !== 'tabs' && k !== 'at')) return bad('windowDrop takes { tabs, at }');
    const tabs = tabIdsOf(arg.tabs);
    const at = point(arg.at);
    if (!tabs || !at) return bad('windowDrop takes tabs: up to 200 ids, and at: { x, y } on the screen');
    const over = windowAt(at, this.d.bounds());
    if (over === from) return { ok: true, where: 'stay', window: from };
    if (over) {
      this.move(e, { tabs, to: over });
      return { ok: true, where: 'moved', window: over };
    }
    const opened = this.open(e, { tabs, at });
    return opened.ok ? { ok: true, where: 'opened', window: opened.window } : opened;
  }

  /** Tabs that no longer exist: no window holds them. */
  forget(e: Caller, arg: unknown): WindowReply {
    if (!this.caller(e)) return bad('not from the app window');
    const tabs = tabIdsOf(arg);
    if (!tabs) return bad('windowForget takes up to 200 tab ids');
    this.leave(this.reg.forget(tabs));
    return { ok: true };
  }

  /** An extra window was closed by the person: its tabs go back to the main window. */
  closed(id: string): void {
    if (id === MAIN || !this.reg.has(id)) return;
    this.reg.close(id);
    this.d.changed();
  }

  private leave(emptied: string[]): void {
    for (const id of emptied) this.d.discard(id);
    this.d.changed();
  }

  private caller(e: Caller): string | null {
    return fromWindow(e, this.origin) ? this.d.idOf(e.sender.id) : null;
  }
}
