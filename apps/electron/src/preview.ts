// The web tab's pages: <webview> elements the app window draws among its own, so the app's menus and dialogs show over them.
// The window decides what each one gets: no preload, a sandbox, its own session that grants no permission, http(s) only. The session
// is kept on disk, so a sign-in lasts past a restart, and is shared by every web tab. A page's popup (a sign-in window) opens as a
// window of its own under the same rules, keeping window.opener, which a sign-in popup answers its page through.
import {
  app,
  BrowserWindow,
  ipcMain,
  screen,
  session,
  webContents,
  type IpcMainInvokeEvent,
  type WebContents,
  type WebPreferences,
} from 'electron';
import type { DaemonClient } from '@handline/client';
import type { Fail, ShellWebTabNotice } from '@handline/app-core';
import type { Size } from '#src/web-size.ts';
import { CHANNELS, fromWindow } from '#src/bridge.ts';
import { ElementPicker } from '#src/pick.ts';
import { attachable, showable } from '#src/web-address.ts';
import { PageEndpoints } from '#src/web-endpoint.ts';
import { followHost } from '#src/web-hold.ts';
import { WebTabs } from '#src/web-tabs.ts';
import { saveInto } from '#src/web-download.ts';
import { sizeOf, TabSizes } from '#src/web-size.ts';

const PARTITION = 'persist:preview';
const bad = (message: string): Fail<'bad_request'> => ({ ok: false, code: 'bad_request', message });

/** The preferences a web tab's page runs with, whatever the app window asked for. */
export function lockDown(prefs: WebPreferences): void {
  delete prefs.preload;
  prefs.nodeIntegration = false;
  prefs.nodeIntegrationInSubFrames = false;
  prefs.contextIsolation = true;
  prefs.sandbox = true;
  prefs.webSecurity = true;
  prefs.partition = PARTITION;
}

/** Sets the window's <webview> pages to the rules above. */
export function guardWebviews(w: BrowserWindow): void {
  // Its own session grants the page no permission (camera, microphone, location...): Electron grants every one by default.
  const own = session.fromPartition(PARTITION);
  own.setPermissionRequestHandler((_wc, _permission, grant) => grant(false));
  own.setPermissionCheckHandler(() => false);
  w.webContents.on('will-attach-webview', (e, prefs, params) => {
    if (!attachable(params.src)) return e.preventDefault();
    lockDown(prefs);
    params.partition = PARTITION;
  });
  w.webContents.on('did-attach-webview', (_e, guest) => guard(guest));
}

/** A web tab's page, or a popup of one: it stays on http(s) wherever it goes, and its popups open under the same rules. */
function guard(page: WebContents): void {
  page.setWindowOpenHandler(({ url }) =>
    showable(url)
      ? {
          action: 'allow',
          overrideBrowserWindowOptions: {
            autoHideMenuBar: true,
            webPreferences: { sandbox: true, contextIsolation: true, nodeIntegration: false, webSecurity: true },
          },
        }
      : { action: 'deny' },
  );
  page.on('did-create-window', (popup) => guard(popup.webContents));
  const keep = (e: { url: string; preventDefault(): void }) => void (!showable(e.url) && e.preventDefault());
  page.on('will-navigate', keep);
  page.on('will-frame-navigate', keep);
  page.on('will-redirect', keep);
}

/** The web tab page with this id, which must be one the calling window holds. */
function ownPage(e: IpcMainInvokeEvent, origin: string, id: unknown): { ok: true; page: WebContents } | Fail<'bad_request'> {
  if (!fromWindow(e, origin)) return bad('not from the app window');
  if (typeof id !== 'number') return bad('id is a number');
  const page = webContents.fromId(id);
  if (!page || page.hostWebContents !== e.sender) return bad('not a page of this window');
  return { ok: true, page };
}

/** The window's size for a tab (null for the pane's own) and the pane it is drawn in. */
async function setSize({
  e,
  origin,
  sizes,
  arg,
}: {
  e: IpcMainInvokeEvent;
  origin: string;
  sizes: TabSizes;
  arg: unknown;
}): Promise<{ ok: true } | Fail<'bad_request'>> {
  if (!fromWindow(e, origin)) return bad('not from the app window');
  const { tab, size, pane } = (arg ?? {}) as { tab?: unknown; size?: unknown; pane?: unknown };
  const s = sizeOf(size);
  const p = pane === undefined ? undefined : sizeOf(pane);
  if (typeof tab !== 'string' || !tab || s === undefined || (pane !== undefined && !p)) return bad('a tab, a size or null, and a pane');
  await sizes.set(tab, { size: s, ...(p ? { pane: p } : {}) });
  return { ok: true };
}

/** A web tab's page as drawn now, for the person to mark: the page is named by its id, and must be one this window holds. */
export async function capturePage(
  e: IpcMainInvokeEvent,
  origin: string,
  id: unknown,
): Promise<{ ok: true; png: string } | Fail<'bad_request' | 'unavailable'>> {
  const own = ownPage(e, origin, id);
  if (!own.ok) return own;
  const image = await own.page.capturePage();
  return image.isEmpty()
    ? { ok: false, code: 'unavailable', message: 'The page is blank.' }
    : { ok: true, png: image.toPNG().toString('base64') };
}

/** The app window's calls on a web tab's page: its picture, an element the person picks in it (pick.ts), and which page shows each
 * tab, which the daemon is told with the page's endpoint (web-tabs.ts). */
export function handlePreview(origin: string, client: DaemonClient): void {
  const picker = new ElementPicker(origin, { page: (id) => webContents.fromId(id) });
  ipcMain.handle(CHANNELS.capturePreview, (e, id) => capturePage(e, origin, id));
  ipcMain.handle(CHANNELS.pickElement, (e, id) => picker.pick(e, id));
  ipcMain.handle(CHANNELS.cancelPick, (e, id) => picker.cancel(e, id));
  let window: WebContents | null = null; // the app window that serves web tabs, which the daemon's notices go on to
  const forward = (n: ShellWebTabNotice) => void (window && !window.isDestroyed() && window.send(CHANNELS.webTabNotice, n));
  const sizes = new TabSizes();
  const sized = async (page: WebContents, size: Size | null) => {
    const tab = sizes.tabOf(page);
    if (!tab) throw new Error('the page is not a tab now');
    await sizes.set(tab, { size });
    forward({ kind: 'webtab_size', tab, size });
  };
  const tabs = new WebTabs(origin, {
    page: (id) => webContents.fromId(id),
    endpoints: new PageEndpoints({ sized: (page, size) => sized(page as WebContents, size) }),
    call: (method, params) => client.call(method, params as never),
    forward,
    shown: (tab, page) => void sizes.show(tab, page as WebContents | null),
    scale: (page) => {
      const host = page.hostWebContents as WebContents | null;
      const win = host && BrowserWindow.fromWebContents(host);
      return win ? screen.getDisplayMatching(win.getBounds()).scaleFactor : screen.getPrimaryDisplay().scaleFactor;
    },
  });
  ipcMain.handle(CHANNELS.webTabSize, (e, arg) => setSize({ e, origin, sizes, arg }));
  ipcMain.handle(CHANNELS.webTabDevTools, (e, id) => {
    const page = ownPage(e, origin, id);
    if (!page.ok) return page;
    page.page.openDevTools({ mode: 'detach' });
    return { ok: true };
  });
  session.fromPartition(PARTITION).on(
    'will-download',
    saveInto(
      () => app.getPath('downloads'),
      (name, ok) => forward({ kind: 'webtab_download', name, ok }),
    ),
  );
  ipcMain.handle(CHANNELS.webTab, (e, arg) => tabs.show(e, arg));
  ipcMain.handle(CHANNELS.webTabsReady, (e) => {
    const said = tabs.ready(e);
    if (said.ok && window !== e.sender) {
      window = e.sender;
      const w = e.sender;
      followHost(w, () => tabs.outside(null));
      w.once('destroyed', () => {
        if (window !== w) return;
        window = null;
        tabs.unready();
      });
    }
    return said;
  });
  client.webTab.add((n) => tabs.notice(n));
  client.onState((st) => (st === 'open' ? tabs.tellAll() : tabs.forget()));
}
