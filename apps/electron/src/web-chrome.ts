// A person's right-click and reload keys in a web tab's page, as a browser's: the page's menu (copy and paste, a link, an image,
// Inspect Element), and Cmd-R reloading the page, not the app window. An agent's input gets none of it: its keys reach the page as
// sent, and its right-click opens no menu on the person's screen.
import { showable } from '#src/web-address.ts';

/** The part of Electron's context-menu params this reads. */
export interface MenuParams {
  x: number;
  y: number;
  linkURL: string;
  srcURL: string;
  mediaType: string;
  selectionText: string;
  isEditable: boolean;
  editFlags: { canUndo: boolean; canRedo: boolean; canCut: boolean; canCopy: boolean; canPaste: boolean; canSelectAll: boolean };
}

/** The part of Electron's before-input-event input this reads. */
export type KeyInput = { type: string; key?: string; code?: string; meta?: boolean; control?: boolean; alt?: boolean; shift?: boolean };

/** The part of a web tab's page (WebContents) this uses. */
export interface ChromePage {
  readonly id: number;
  isDestroyed(): boolean;
  undo(): void;
  redo(): void;
  cut(): void;
  copy(): void;
  paste(): void;
  selectAll(): void;
  copyImageAt(x: number, y: number): void;
  inspectElement(x: number, y: number): void;
  reload(): void;
  reloadIgnoringCache(): void;
  navigationHistory: { canGoBack(): boolean; canGoForward(): boolean; goBack(): void; goForward(): void };
  on(event: 'context-menu', listener: (e: unknown, p: MenuParams) => void): unknown;
  on(event: 'before-input-event', listener: (e: { preventDefault(): void }, input: KeyInput) => void): unknown;
  removeListener(event: 'context-menu', listener: (e: unknown, p: MenuParams) => void): unknown;
  removeListener(event: 'before-input-event', listener: (e: { preventDefault(): void }, input: KeyInput) => void): unknown;
}

export type Item = { label: string; enabled?: boolean; run: () => void } | 'separator';

export interface ChromeDeps {
  /** Whether the page's input now is an agent's (web-endpoint.ts marks it around its own input calls) or a watch's. */
  acting(page: { id: number }): boolean;
  /** Whether the tab's input comes from elsewhere now (an agent, or a person watching from another device): its right-click opens
   * no menu here. */
  elsewhere(tab: string): boolean;
  /** Opens a link in a new web tab beside this one (the app window does). */
  openTab(tab: string, url: string): void;
  /** Shows the menu over the page. */
  popup(page: ChromePage, items: Item[]): void;
  openExternal(url: string): void;
  copyText(text: string): void;
  mac: boolean;
}

/** Groups of items with a separator between each that has any. */
const joined = (groups: Item[][]): Item[] => groups.filter((g) => g.length).flatMap((g, i) => (i ? ['separator' as const, ...g] : g));

/** The page's menu at the spot the person right-clicked, as a browser's: what it offers depends on what is under the pointer. */
export function menuItems({ tab, page, p, d }: { tab: string; page: ChromePage; p: MenuParams; d: ChromeDeps }): Item[] {
  const link = showable(p.linkURL) ? p.linkURL : '';
  const image = p.mediaType === 'image' && p.srcURL ? p.srcURL : '';
  const f = p.editFlags;
  const links: Item[] = link
    ? [
        { label: 'Open Link in New Tab', run: () => d.openTab(tab, link) },
        { label: 'Open Link in Browser', run: () => d.openExternal(link) },
        { label: 'Copy Link Address', run: () => d.copyText(link) },
      ]
    : [];
  const images: Item[] = image
    ? [
        { label: 'Copy Image', run: () => page.copyImageAt(p.x, p.y) },
        { label: 'Copy Image Address', run: () => d.copyText(image) },
      ]
    : [];
  const undo: Item[] = p.isEditable
    ? [
        { label: 'Undo', enabled: f.canUndo, run: () => page.undo() },
        { label: 'Redo', enabled: f.canRedo, run: () => page.redo() },
      ]
    : [];
  const copy = { label: 'Copy', enabled: f.canCopy, run: () => page.copy() };
  const edit: Item[] = p.isEditable
    ? [
        { label: 'Cut', enabled: f.canCut, run: () => page.cut() },
        copy,
        { label: 'Paste', enabled: f.canPaste, run: () => page.paste() },
        { label: 'Select All', enabled: f.canSelectAll, run: () => page.selectAll() },
      ]
    : p.selectionText
      ? [copy]
      : [];
  const h = page.navigationHistory;
  const nav: Item[] =
    link || image || p.isEditable || p.selectionText
      ? []
      : [
          { label: 'Back', enabled: h.canGoBack(), run: () => h.goBack() },
          { label: 'Forward', enabled: h.canGoForward(), run: () => h.goForward() },
          { label: 'Reload', run: () => page.reload() },
        ];
  const inspect: Item[] = [{ label: 'Inspect Element', run: () => page.inspectElement(p.x, p.y) }];
  return joined([links, images, undo, edit, nav, inspect]);
}

/** Whether a key pressed in the page reloads it (Cmd-R, Ctrl-R off the Mac, or F5; with Shift, past the cache), which goes to the
 * page here, not on to the app menu's Reload of the whole window. Every other key is the page's. */
export function reloadKey(input: KeyInput, { mac }: { mac: boolean }): 'reload' | 'hard-reload' | null {
  if (input.type !== 'keyDown' || input.alt) return null;
  const mod = mac ? !!input.meta && !input.control : !!input.control && !input.meta;
  const plain = !input.meta && !input.control;
  const key = (input.key ?? '').toLowerCase();
  // By the key's place only where it types no Latin letter (Cyrillic, say): on Dvorak the R place is P.
  const r = key === 'r' || (!/^[a-z]$/.test(key) && input.code === 'KeyR');
  if ((mod && r) || (plain && input.key === 'F5')) return input.shift ? 'hard-reload' : 'reload';
  return null;
}

/** Follows the person's right-clicks and reload keys on tab's page; answers what stops following. */
export function followChrome(tab: string, page: ChromePage, d: ChromeDeps): () => void {
  const onMenu = (_e: unknown, p: MenuParams) => {
    if (!d.elsewhere(tab)) d.popup(page, menuItems({ tab, page, p, d }));
  };
  const onKey = (e: { preventDefault(): void }, input: KeyInput) => {
    const act = d.acting(page) ? null : reloadKey(input, { mac: d.mac });
    if (!act) return;
    e.preventDefault();
    if (act === 'reload') page.reload();
    else page.reloadIgnoringCache();
  };
  page.on('context-menu', onMenu);
  page.on('before-input-event', onKey);
  return () => {
    if (page.isDestroyed()) return;
    page.removeListener('context-menu', onMenu);
    page.removeListener('before-input-event', onKey);
  };
}

/** Follows each tab's page from when the tab shows it until it shows none or another. */
export class ChromeFollower {
  private followed = new Map<string, { page: ChromePage; off: () => void }>();
  private d: ChromeDeps;
  constructor(d: ChromeDeps) {
    this.d = d;
  }
  shown(tab: string, page: ChromePage | null): void {
    const was = this.followed.get(tab);
    if (was?.page === page) return;
    was?.off();
    this.followed.delete(tab);
    if (page) this.followed.set(tab, { page, off: followChrome(tab, page, this.d) });
  }
}
