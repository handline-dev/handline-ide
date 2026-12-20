// A person's right-click and browser keys in a web tab's page, as a browser's: the page's menu, Cmd-R reloading the page, not the app
// window, and the keys the page leaves alone (find, address bar, back, forward, zoom), which reach the app menu only then. An agent's
// input gets none of it: its keys reach the page as sent, and its right-click opens no menu on the person's screen.
import { isShortcut, SHORTCUTS, type ShortcutId } from '@handline/app-core/shared';
import { MENU_KEYS } from '#src/app-menu.ts';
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
  getZoomLevel(): number;
  setZoomLevel(level: number): void;
  navigationHistory: { canGoBack(): boolean; canGoForward(): boolean; goBack(): void; goForward(): void };
  on(event: 'context-menu', listener: (e: unknown, p: MenuParams) => void): unknown;
  on(event: 'before-input-event', listener: (e: { preventDefault(): void }, input: KeyInput) => void): unknown;
  on(event: 'input-event', listener: (e: unknown, input: Press) => void): unknown;
  removeListener(event: 'context-menu', listener: (e: unknown, p: MenuParams) => void): unknown;
  removeListener(event: 'before-input-event', listener: (e: { preventDefault(): void }, input: KeyInput) => void): unknown;
  removeListener(event: 'input-event', listener: (e: unknown, input: Press) => void): unknown;
}

export type Item = { label: string; enabled?: boolean; run: () => void } | 'separator';

/** A browser key's action (app-menu.ts): find in the page, the address bar, back and forward, zoom. */
export type WebAct = 'find' | 'address' | 'back' | 'forward' | 'zoom-in' | 'zoom-out' | 'zoom-reset';
/** The keys of each act's menu item, as keyOf names them. */
const ACT_KEYS: Record<WebAct, string[]> = {
  find: ['f'],
  address: ['l'],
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
  /** Presses the person's key in the app page that holds the page, as a key of its own document. */
  appKey(page: ChromePage, input: KeyInput): void;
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

/** The app keys the app page carries out (Cmd-W, Search, the sidebar, the tab keys): the menu's own (MENU_KEYS) stay the menu's. */
const APP_KEYS = (Object.keys(SHORTCUTS) as ShortcutId[]).filter((id) => SHORTCUTS[id].scope === 'app' && !MENU_KEYS.includes(id));

/** Where a key pressed in a web tab's page goes to the app page instead: one of the app's keys, never the page's, as in a browser; or Cmd
 *  (Ctrl off a Mac) going down or up alone, which the app page shows its key hints by and the page goes on seeing. */
export function appKeyOf(input: KeyInput, { mac }: { mac: boolean }): 'chord' | 'mod' | null {
  if (input.key === (mac ? 'Meta' : 'Control') && (input.type === 'keyDown' || input.type === 'keyUp')) return 'mod';
  if (input.type !== 'keyDown') return null;
  const e = {
    key: input.key ?? '',
    code: input.code,
    metaKey: !!input.meta,
    ctrlKey: !!input.control,
    altKey: !!input.alt,
    shiftKey: !!input.shift,
  };
  return APP_KEYS.some((id) => isShortcut(id, e, { mac })) ? 'chord' : null;
}

/** The script that presses a key of a page's input in the app page, as a key of its own document. */
export function keyScript(input: KeyInput): string {
  const init = {
    key: input.key ?? '',
    code: input.code ?? '',
    metaKey: !!input.meta,
    ctrlKey: !!input.control,
    altKey: !!input.alt,
    shiftKey: !!input.shift,
    bubbles: true,
    cancelable: true,
  };
  const type = input.type === 'keyUp' ? 'keyup' : 'keydown';
  return `/* copy-ok: a script */ document.body.dispatchEvent(new KeyboardEvent(${JSON.stringify(type)}, ${JSON.stringify(init)}))`;
}

/** Follows the person's right-clicks, reload keys and app keys on tab's page; answers what stops following. */
export function followChrome(tab: string, page: ChromePage, d: ChromeDeps): () => void {
  const onMenu = (_e: unknown, p: MenuParams) => {
    if (!d.elsewhere(tab)) d.popup(page, menuItems({ tab, page, p, d }));
  };
  const onKey = (e: { preventDefault(): void }, input: KeyInput) => {
    if (d.acting(page)) return;
    const app = appKeyOf(input, { mac: d.mac });
    if (app) d.appKey(page, input);
    if (app === 'chord') return e.preventDefault();
    const act = reloadKey(input, { mac: d.mac });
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

type KeyDown = { id: number; agent: boolean; n: number };

/** Follows each tab's page from when the tab shows it until it shows none or another, and where the person and the agents press. */
export class ChromeFollower {
  private followed = new Map<string, { page: ChromePage; off: () => void }>();
  /** Where the person last pressed a key or the mouse, a tab's page or the window: where a menu item clicked goes. Electron's focused
   * page can be one the window has hidden since. */
  private pressed: { id: number } | null = null;
  /** Where each key last went down with Cmd, Ctrl or Alt, which every menu key has, and whose it was: a key the page left alone reaches
   * the menu after a trip to the page, in which other keys may go down elsewhere. */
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

  /** A browser key the page it went to left alone (the app menu gets it only then), or the menu item clicked (byKey false), on the tab
   * of that page. False when that is not a tab's page. */
  act(act: WebAct, { byKey }: { byKey: boolean }): boolean {
    const to = byKey
      ? ACT_KEYS[act].map((k) => this.keys.get(k)).reduce((a, b) => ((b?.n ?? 0) > (a?.n ?? 0) ? b : a))
      : this.pressed && { ...this.pressed, agent: false };
    const tab = to ? [...this.followed].find(([, f]) => f.page.id === to.id)?.[0] : undefined;
    if (!to || tab === undefined) return false;
    if (to.agent || this.d.elsewhere(tab)) return true;
    const page = this.followed.get(tab)!.page;
    const h = page.navigationHistory;
    if (act === 'find' || act === 'address') this.d.bar(tab, act);
    else if (act === 'back') void (h.canGoBack() && h.goBack());
    else if (act === 'forward') void (h.canGoForward() && h.goForward());
    else page.setZoomLevel(zoomed(page.getZoomLevel(), act));
    return true;
  }
}
