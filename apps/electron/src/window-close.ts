// One close rule for every window the app makes. A window showing the app's own page leaves Cmd-W to that page, whose stack closes its
// top layer, then a tab, then a secondary window itself; Cmd-W never closes the main window from here, and Shift-Cmd-W stays the menu's.
// A window showing a foreign page (a sign-in popup a web tab opened) closes on Cmd-W, as a browser's popup does.

/** The part of Electron's before-input-event input this reads. */
type KeyInput = { type: string; key?: string; code?: string; meta?: boolean; control?: boolean; alt?: boolean; shift?: boolean };

/** Cmd-W on a Mac, Ctrl-W elsewhere: by the key's letter, or by its place where it types no Latin letter (Cyrillic, say). */
export function closeChord(input: KeyInput, { mac }: { mac: boolean }): boolean {
  if (input.type !== 'keyDown' || input.alt || input.shift) return false;
  const mod = mac ? !!input.meta && !input.control : !!input.control && !input.meta;
  const key = (input.key ?? '').toLowerCase();
  return mod && (key === 'w' || (!/^[\x20-\x7e]$/.test(key) && input.code === 'KeyW')); // Dvorak's W place types ',': not W
}

/** Whether the page at url is the app's own: anything else in a window of the app is a foreign page. */
export function appPage(url: string, origin: string): boolean {
  try {
    return new URL(url).origin === origin;
  } catch {
    return false;
  }
}

/** The part of a BrowserWindow the rule uses. */
export interface ClosableWindow {
  close(): void;
  webContents: {
    getURL(): string;
    on(event: 'before-input-event', listener: (e: { preventDefault(): void }, input: KeyInput) => void): unknown;
  };
}

/** Gives w the close rule; what it shows is read at each key, so a window that navigates is judged by its page then. */
export function followCloseRule(w: ClosableWindow, { origin, mac }: { origin: string; mac: boolean }): void {
  w.webContents.on('before-input-event', (e, input) => {
    const url = w.webContents.getURL();
    if (!closeChord(input, { mac }) || !url || appPage(url, origin)) return; // a window loading nothing yet may be the main one
    e.preventDefault();
    w.close();
  });
}

/** The app's hook for each window it creates. */
export interface WindowSource {
  on(event: 'browser-window-created', listener: (e: unknown, w: ClosableWindow) => void): unknown;
}

let following = false;
/** Gives the close rule to every window the app creates from now on, the main window, the debug window and each popup alike, so no
 *  window kind can miss it; once per run. */
export function closeRuleForAll(app: WindowSource, o: { origin: string; mac: boolean }): void {
  if (following) return;
  following = true;
  app.on('browser-window-created', (_e, w) => followCloseRule(w, o));
}
