// Which app window holds which tab. The main process is the one owner: a tab is in exactly one window, the main window holds every tab
// no other window does, and each window's page shows only its own. An extra window keeps its tabs and its frame in a file, so a
// relaunch opens it again where it was.
import fs from 'node:fs';
import path from 'node:path';
import { frameOf, type Frame } from '#src/window-state.ts';

export const MAIN = 'main';
const MAX_TABS = 200;
const MAX_ID = 512;

/** What a window's page is told: the tabs it holds (an extra window), and the ones held by extra windows (so the main page hides them). */
export type WindowView = { id: string; main: boolean; tabs: string[]; away: string[] };

type Extra = { tabs: string[]; frame: Frame | null };

/** The tab ids a page named: a list of distinct short strings, or null when it is not one. */
export function tabIdsOf(v: unknown): string[] | null {
  if (!Array.isArray(v) || v.length === 0 || v.length > MAX_TABS) return null;
  if (!v.every((t) => typeof t === 'string' && t.length > 0 && t.length <= MAX_ID)) return null;
  return [...new Set(v as string[])];
}

export class TabWindows {
  private extras = new Map<string, Extra>();
  private next = 1;

  /** The window that holds the tab. */
  ownerOf(tab: string): string {
    for (const [id, e] of this.extras) if (e.tabs.includes(tab)) return id;
    return MAIN;
  }

  has(id: string): boolean {
    return id === MAIN || this.extras.has(id);
  }

  /** The extra windows, in the order they were made. */
  ids(): string[] {
    return [...this.extras.keys()];
  }

  frameOf(id: string): Frame | null {
    return this.extras.get(id)?.frame ?? null;
  }

  view(id: string): WindowView {
    const away = [...this.extras.values()].flatMap((e) => e.tabs);
    return id === MAIN ? { id, main: true, tabs: [], away } : { id, main: false, tabs: [...(this.extras.get(id)?.tabs ?? [])], away };
  }

  /** A new extra window holding these tabs, taken from whichever window held them; the windows that empties come back as `emptied`. */
  open(tabs: string[], frame: Frame | null = null): { id: string; emptied: string[] } {
    const id = this.freshId();
    const emptied = this.take(tabs);
    this.extras.set(id, { tabs: [...tabs], frame });
    return { id, emptied };
  }

  /** The tabs go to window `to` (the main window, or an extra one), out of whichever held them; the extra windows that empties come back. */
  move(tabs: string[], to: string): { emptied: string[] } | null {
    if (!this.has(to)) return null;
    const moving = tabs.filter((t) => this.ownerOf(t) !== to);
    const emptied = this.take(moving);
    this.extras.get(to)?.tabs.push(...moving);
    return { emptied };
  }

  /** Tabs that no longer exist leave the registry; the extra windows that empties come back. */
  forget(tabs: string[]): string[] {
    return this.take(tabs);
  }

  /** The window closes: its tabs go back to the main window, which holds every tab no extra window does. */
  close(id: string): string[] {
    const e = this.extras.get(id);
    this.extras.delete(id);
    return e?.tabs ?? [];
  }

  setFrame(id: string, frame: Frame): void {
    const e = this.extras.get(id);
    if (e) e.frame = frame;
  }

  private take(tabs: string[]): string[] {
    const emptied: string[] = [];
    for (const [id, e] of this.extras) {
      const had = e.tabs.length;
      e.tabs = e.tabs.filter((t) => !tabs.includes(t));
      if (had > 0 && e.tabs.length === 0) emptied.push(id);
    }
    for (const id of emptied) this.extras.delete(id);
    return emptied;
  }

  private freshId(): string {
    while (this.extras.has(`w${this.next}`)) this.next++;
    return `w${this.next++}`;
  }

  toJSON(): { next: number; extras: { id: string; tabs: string[]; frame: Frame | null }[] } {
    return { next: this.next, extras: [...this.extras].map(([id, e]) => ({ id, tabs: e.tabs, frame: e.frame })) };
  }

  /** Reads what toJSON wrote; a window with no tab, or a tab already held by an earlier window, is dropped. */
  static from(raw: unknown): TabWindows {
    const reg = new TabWindows();
    const saved = raw as { extras?: unknown; next?: unknown } | null;
    if (typeof saved?.next === 'number' && Number.isInteger(saved.next) && saved.next > 0) reg.next = saved.next; // ids are never reused: a layout is kept under one
    const list = saved?.extras;
    if (!Array.isArray(list)) return reg;
    for (const item of list as { id?: unknown; tabs?: unknown; frame?: unknown }[]) {
      const tabs = tabIdsOf(item?.tabs)?.filter((t) => reg.ownerOf(t) === MAIN);
      if (typeof item?.id !== 'string' || !/^w\d+$/.test(item.id) || reg.extras.has(item.id) || !tabs?.length) continue;
      reg.extras.set(item.id, { tabs, frame: frameOf(item.frame) });
      reg.next = Math.max(reg.next, Number(item.id.slice(1)) + 1);
    }
    return reg;
  }
}

export function readWindows(file: string): TabWindows {
  try {
    const text = fs.readFileSync(file, 'utf8');
    return TabWindows.from(JSON.parse(text));
  } catch {
    return new TabWindows();
  }
}

export function writeWindows(file: string, reg: TabWindows): void {
  try {
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(`${file}.tmp`, JSON.stringify(reg));
    fs.renameSync(`${file}.tmp`, file);
  } catch {
    /* a registry that cannot be kept still serves this run */
  }
}

/** Which window a screen point is in: the extra windows are asked first (they sit above), the main one last; null when it is in none. */
export function windowAt(
  at: { x: number; y: number },
  bounds: [id: string, b: { x: number; y: number; width: number; height: number }][],
): string | null {
  const hit = (b: { x: number; y: number; width: number; height: number }) =>
    at.x >= b.x && at.x < b.x + b.width && at.y >= b.y && at.y < b.y + b.height;
  const found = bounds.filter(([, b]) => hit(b)).map(([id]) => id);
  return found.find((id) => id !== MAIN) ?? found[0] ?? null;
}
