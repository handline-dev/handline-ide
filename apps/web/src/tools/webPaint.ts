// A web tab's page in the desktop shell: an offscreen page the shell keeps (window.handline.webPaint), drawn on the tab's canvas in its
// slot. This opens and closes each page, knows its id once it answers, and hands what each page says to what the tab shows: its
// address, title and state (webTitles), a find's count, a dropdown it opens and its cursor.
import type { ShellApi } from '@handline/app-core/shared';
import { listeners } from '#src/persist/store.ts';
import { shell } from '#src/shell.ts';
import { webAgents } from '#src/tools/webAgents.ts';
import { webTitles } from '#src/tools/webTitles.ts';

/** What the window asks of a page, and what the page says, read off ShellApi. */
type PaintAct = Parameters<NonNullable<ShellApi['webPaint']>>[0];
type PaintNotice = Parameters<Parameters<NonNullable<ShellApi['onWebPaint']>>[0]>[0];

/** Whether this app draws web tabs from the shell's pages (else a web tab is an iframe, in a plain browser). */
export const painted = () => !!shell()?.webPaint;

/** A dropdown a page opened: its box in the page's CSS pixels and its choices. */
export type Opened = Pick<Extract<PaintNotice, { kind: 'select' }>, 'box' | 'options' | 'selected'>;

type Page = { url: string; partition: string; id: number | null; cursor: string; select: Opened | null; found: Set<Found> };
type Found = (active: number, count: number) => void;
const pages = new Map<string, Page>();
const { emit, subscribe } = listeners();
export const subscribePaint = subscribe;

/** Asks the shell; a refusal is the page's to show (gone, failed), never a toast of the person's own act. */
const act = (a: PaintAct) =>
  shell()
    ?.webPaint?.(a)
    .catch(() => null) ?? Promise.resolve(null);

/** Opens the tab's page in `partition` at `size`; one open there already goes to `url` when that is a new one, and one open in another
 * partition is made anew. */
export function openPaint(tab: string, o: { url: string; partition: string; width: number; height: number }): void {
  const had = pages.get(tab);
  if (had?.partition === o.partition) {
    if (had.url !== o.url) void act({ act: 'load', tab, url: o.url });
    had.url = o.url;
    return;
  }
  if (had) closePaint(tab);
  const p: Page = { url: o.url, partition: o.partition, id: null, cursor: '', select: null, found: new Set() };
  pages.set(tab, p);
  const size = { width: Math.max(1, Math.round(o.width)), height: Math.max(1, Math.round(o.height)) };
  void act({ act: 'open', tab, url: o.url, partition: o.partition, ...size }).then((r) => {
    if (pages.get(tab) !== p || !r?.ok || !('id' in r)) return;
    p.id = r.id;
    emit();
  });
}

/** The tab is asked for `url`, whose session is not known yet: the next address the open page is given loads, also the one it was on. */
export function leavePaint(tab: string, url: string): void {
  const had = pages.get(tab);
  if (had && had.url !== url) had.url = '';
}

export function closePaint(tab: string): void {
  if (!pages.delete(tab)) return;
  void act({ act: 'close', tab });
  emit();
}

/** The page's id once the shell gave it, by which the shell's other web tab calls name it. */
export const paintId = (tab: string): number | null => pages.get(tab)?.id ?? null;
export const paintCursor = (tab: string): string => pages.get(tab)?.cursor ?? '';
export const paintSelect = (tab: string): Opened | null => pages.get(tab)?.select ?? null;
/** Whether the tab's page is open here (a crashed one is not, until it is opened again). */
export const hasPaint = (tab: string): boolean => pages.has(tab);

/** Something the tab's page is asked to do. */
export function paintAct(tab: string, a: PaintAct extends infer A ? (A extends { tab: string } ? Omit<A, 'tab'> : never) : never) {
  if (!pages.has(tab)) return;
  if (a.act === 'choose') {
    const p = pages.get(tab)!;
    p.select = null;
    emit();
  }
  void act({ ...a, tab });
}

/** Calls back with each find's active match and count until the answer is called. */
export function onPaintFound(tab: string, f: Found): () => void {
  const p = pages.get(tab);
  p?.found.add(f);
  return () => void p?.found.delete(f);
}

/** What a page says. A tab with no page here says nothing. */
function heard(n: PaintNotice): void {
  const p = pages.get(n.tab);
  if (!p) return;
  if (n.kind === 'state') {
    webTitles.state(n.tab, { loading: n.loading, back: n.canBack, forward: n.canForward });
    // A page loaded again with the title it had says no new title: its loaded state carries it.
    if (!n.loading && n.title && /^https?:/.test(n.url)) webTitles.title(n.tab, n.title);
  } else if (n.kind === 'navigated') webTitles.at(n.tab, n.url, n.main);
  else if (n.kind === 'title') webTitles.title(n.tab, n.title);
  else if (n.kind === 'failed') webTitles.failed(n.tab, { url: n.url, code: n.code, text: n.text });
  else if (n.kind === 'found') for (const f of p.found) f(n.active, n.count);
  else if (n.kind === 'cursor' || n.kind === 'select') {
    if (n.kind === 'cursor') p.cursor = n.cursor;
    else p.select = { box: n.box, options: n.options, selected: n.selected };
    emit();
  } else if (n.kind === 'gone') {
    // A page that crashed is opened again where it was, as a browser's Reload of a crashed tab does; one that closed itself
    // (window.close) closes its tab, as in a browser. A page the app closed is not here to say so.
    pages.delete(n.tab);
    emit();
    if (n.why === 'closed') webAgents.apply({ kind: 'webtab_close', tab: n.tab });
  }
}

let off: (() => void) | undefined;
/** Hears the shell's pages, once for the app. */
export function hearPaint(): () => void {
  off ??= shell()?.onWebPaint?.(heard);
  return () => {
    off?.();
    off = undefined;
  };
}
