// A person's right-click and browser keys in a web tab's page, as a browser's: the page's menu, and the app menu's browser keys (find,
// address bar, back, forward, zoom) acting on the tab whose page the key went to. An agent's input gets none of it: its right-click
// opens no menu on the person's screen.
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

/** The part of Electron's input-event input this reads. */
export type Press = { type: string; key?: string; code?: string; modifiers?: string[] };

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
  getZoomLevel(): number;
  setZoomLevel(level: number): void;
  navigationHistory: { canGoBack(): boolean; canGoForward(): boolean; goBack(): void; goForward(): void };
  on(event: 'context-menu', listener: (e: unknown, p: MenuParams) => void): unknown;
  on(event: 'input-event', listener: (e: unknown, input: Press) => void): unknown;
  removeListener(event: 'context-menu', listener: (e: unknown, p: MenuParams) => void): unknown;
  removeListener(event: 'input-event', listener: (e: unknown, input: Press) => void): unknown;
}

export type Item = { label: string; enabled?: boolean; run: () => void } | 'separator';

/** A browser key's action (app-menu.ts): find in the page, the address bar, reload, back and forward, zoom. */
export type WebAct = 'find' | 'address' | 'reload' | 'back' | 'forward' | 'zoom-in' | 'zoom-out' | 'zoom-reset';
/** How an act was asked: by its key, or by a click on its menu item; and the web tab with the keys then, if any. */
export type WebHow = { byKey: boolean; focused?: string | null };
/** The keys of each act's menu item, as keyOf names them. */
const ACT_KEYS: Record<WebAct, string[]> = {
  find: ['f'],
  address: ['l'],
  reload: ['r'],
  back: ['[', 'arrowleft'],
  forward: [']', 'arrowright'],
  'zoom-in': ['=', '+'],
  'zoom-out': ['-'],
  'zoom-reset': ['0'],
};
/** A key by its letter, or by its place where it types no Latin letter (Cyrillic, say). */
const keyOf = (p: Press) => {
  const k = (p.key ?? '').toLowerCase();
  const place = /^Key[A-Z]$/.test(p.code ?? '') && !/^[a-z]$/.test(k) ? p.code!.slice(3).toLowerCase() : '';
  return place || k;
};
/** The acts only a web tab has: with the keys on its bar in the window, they go to the tab too. */
const TAB_ONLY: readonly WebAct[] = ['find', 'address', 'reload'];
/** The acts the tab's bar carries out, in the window. */
export type BarAct = Extract<WebAct, 'find' | 'address'>;

/** The zoom level after a zoom act, in the steps the app menu's own zoom took. */
export const zoomed = (level: number, act: Extract<WebAct, `zoom-${string}`>): number =>
  act === 'zoom-reset' ? 0 : level + (act === 'zoom-in' ? 0.5 : -0.5);

type AppWindow = Pick<ChromePage, 'navigationHistory' | 'getZoomLevel' | 'setZoomLevel'>;
/** A browser act outside any tab's page: Back and Forward move through the app's own history, zoom is the window's. */
export function windowAct(win: AppWindow, act: WebAct): void {
  const h = win.navigationHistory;
  if (act === 'back') {
    if (h.canGoBack()) h.goBack();
  } else if (act === 'forward') {
    if (h.canGoForward()) h.goForward();
  } else if (act === 'zoom-in' || act === 'zoom-out' || act === 'zoom-reset') win.setZoomLevel(zoomed(win.getZoomLevel(), act));
}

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
  /** Hands find or the address bar to the tab's bar in the window. */
  bar(tab: string, act: BarAct): void;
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

/** Follows the person's right-clicks on tab's page; answers what stops following. */
export function followChrome(tab: string, page: ChromePage, d: ChromeDeps): () => void {
  const onMenu = (_e: unknown, p: MenuParams) => {
    if (!d.elsewhere(tab)) d.popup(page, menuItems({ tab, page, p, d }));
  };
  page.on('context-menu', onMenu);
  return () => {
    if (page.isDestroyed()) return;
    page.removeListener('context-menu', onMenu);
  };
}

type KeyDown = { id: number; agent: boolean; n: number };

/** Follows each tab's page from when the tab shows it until it shows none or another, and where the person and the agents press. */
export class ChromeFollower {
  private followed = new Map<string, { page: ChromePage; off: () => void }>();
  /** Where the person last pressed a key or the mouse, a tab's page or the window: where a menu item clicked goes. Electron's focused
   * page can be one the window has hidden since. */
  private pressed: { id: number } | null = null;
  /** Where each key last went down with Cmd, Ctrl or Alt, which every menu key has, and whose it was. */
  private keys = new Map<string, KeyDown>();
  private n = 0;
  private d: ChromeDeps;
  constructor(d: ChromeDeps) {
    this.d = d;
  }
  shown(tab: string, page: ChromePage | null): void {
    const was = this.followed.get(tab);
    if (was?.page === page) return;
    was?.off();
    this.followed.delete(tab);
    if (!page) return;
    const stop = followChrome(tab, page, this.d);
    const onPress = (_e: unknown, p: Press) => this.press(page, p, { agent: this.d.acting(page) });
    page.on('input-event', onPress);
    const off = () => {
      stop();
      if (!page.isDestroyed()) page.removeListener('input-event', onPress);
    };
    this.followed.set(tab, { page, off });
  }

  /** A press in a tab's page or in the window. */
  press(target: { id: number }, p: Press, { agent }: { agent: boolean }): void {
    const key = p.type === 'rawKeyDown' || p.type === 'keyDown';
    const chord = p.modifiers?.some((m) => m === 'meta' || m === 'control' || m === 'alt');
    if (key && chord) this.keys.set(keyOf(p), { id: target.id, agent, n: ++this.n });
    if ((key || p.type === 'mouseDown') && !agent) this.pressed = { id: target.id };
  }

  /** The app menu's browser item, by its key (one pressed in a page comes here only while an input method has it; tabAct does the rest) or
   * clicked, on the tab of the page the person is in; find, the address bar and reload else on `focused`, the web tab with the keys. False
   * when there is no such tab. */
  act(act: WebAct, { byKey, focused = null }: WebHow): boolean {
    const to = byKey
      ? ACT_KEYS[act].map((k) => this.keys.get(k)).reduce((a, b) => ((b?.n ?? 0) > (a?.n ?? 0) ? b : a))
      : this.pressed && { ...this.pressed, agent: false };
    const pressed = to ? [...this.followed].find(([, f]) => f.page.id === to.id)?.[0] : undefined;
    const own = focused !== null && TAB_ONLY.includes(act) && this.followed.has(focused) ? focused : undefined;
    const tab = byKey ? (pressed ?? own) : (own ?? pressed);
    if (tab === undefined) return false;
    if (!(tab === pressed && to?.agent)) this.tabAct(tab, act);
    return true;
  }

  /** The person's browser act on the tab, by a key its page left alone too: nothing while its input comes from elsewhere. */
  tabAct(tab: string, act: WebAct): void {
    const page = this.followed.get(tab)?.page;
    if (!page || this.d.elsewhere(tab)) return;
    const h = page.navigationHistory;
    if (act === 'find' || act === 'address') this.d.bar(tab, act);
    else if (act === 'reload') page.reload();
    else if (act === 'back') void (h.canGoBack() && h.goBack());
    else if (act === 'forward') void (h.canGoForward() && h.goForward());
    else page.setZoomLevel(zoomed(page.getZoomLevel(), act));
  }
}
