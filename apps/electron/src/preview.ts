// The web tab's pages: offscreen pages drawn inside the app window (web-paint/), so its menus and dialogs show over them. Each gets no
// preload but the one for its dropdowns, a sandbox, http(s) only and one shared on-disk session that grants no permission, so a sign-in
// lasts a restart. A popup (a sign-in window) has the same rules and a window of its own, and answers its page by window.opener.
import {
  app,
  BrowserWindow,
  clipboard,
  ipcMain,
  Menu,
  screen,
  session,
  shell,
  type IpcMainInvokeEvent,
  type WebContents,
  type WebPreferences,
} from 'electron';
import { isLoopbackUrl, masterOf, type DaemonClient } from '@handline/client';
import type { Fail, ShellApi, ShellWebTabNotice } from '@handline/app-core/shared';
import type { Size } from '#src/web-size.ts';
import { CHANNELS, fromWindow } from '#src/bridge.ts';
import { toPage } from '#src/page-port/main.ts';
import { handleWebPaint, hostOf, tabPage } from '#src/web-paint/app.ts';
import { ElementPicker } from '#src/pick.ts';
import { showable } from '#src/web-address.ts';
import { PageEndpoints } from '#src/web-endpoint.ts';
import { agentRoot, type RootDeps } from '#src/web-agent-files.ts';
import { followFocus, followHost, type Outside } from '#src/web-hold.ts';
import { WebTabs, type TabPage } from '#src/web-tabs.ts';
import { onlyDownloading, openDownloads, saveInto, showDownload } from '#src/web-download.ts';
import { ChromeFollower, windowAct, type Item, type WebAct, type WebHow } from '#src/web-chrome.ts';
import { sizeOf, TabSizes } from '#src/web-size.ts';
import { listenSocks } from '#src/port-socks.ts';
import { OWN, PARTITION, WebMachines } from '#src/web-machines.ts';
import { OwnGuard } from '#src/web-own.ts';
import { keepSessionCookies } from '#src/web-cookies.ts';
import { noClientCertificate } from '#src/web-cert.ts';
import { doorOf, machineDeps, type DoorDeps } from '#src/web-doors.ts';
import { openDoor } from '#src/port-tunnel.ts';
import { isIP } from 'node:net';

/** The machines' sessions, once handlePreview made them: until then a page attaches in this Mac's own only. */
let machines: WebMachines | null = null;
/** Opens a link in a new web tab beside the page's own, once handlePreview made the tabs; false when the page is no tab (a popup). */
let toTab: ((page: WebContents, url: string) => boolean) | null = null;
/** Keeps another machine's tabs off this Mac's own addresses, once handlePreview made it. */
let ownGuard: OwnGuard | null = null;
const bad = (message: string): Fail<'bad_request'> => ({ ok: false, code: 'bad_request', message });

/** The preferences a web tab's page runs with, whatever the app window asked for; `partition` is one attachable() let through. */
export function lockDown(prefs: WebPreferences, partition = PARTITION): void {
  delete prefs.preload;
  prefs.nodeIntegration = false;
  prefs.nodeIntegrationInSubFrames = false;
  prefs.contextIsolation = true;
  prefs.sandbox = true;
  prefs.webSecurity = true;
  prefs.partition = partition;
}

/** The partition a web tab's page asked for, when it may load in it. */
export const attachIn = (asked: string | undefined) => {
  const p = asked || PARTITION;
  return (machines?.attachable(p) ?? p === PARTITION) ? p : null;
};

/** A page's session grants no permission (camera, microphone, location...): Electron grants every one by default. */
function noPermissions(s: Electron.Session): void {
  s.setPermissionRequestHandler((_wc, _permission, grant) => grant(false));
  s.setPermissionCheckHandler(() => false);
}

/** A web tab's page, or a popup of one: it stays on http(s) wherever it goes. A tab's new-tab link opens as a web tab (`tab`), or
 *  in the same page when an agent pressed it; a window it opens with a size (a sign-in) is a popup under the same rules, which keeps
 *  window.opener. */
export function guard(page: WebContents, tab = (p: WebContents, url: string) => toTab?.(p, url) ?? false): void {
  page.setWindowOpenHandler(({ url, disposition }) =>
    showable(url) && !(disposition !== 'new-window' && tab(page, url))
      ? {
          action: 'allow',
          overrideBrowserWindowOptions: {
            autoHideMenuBar: true,
            // shown as a window of its own, never offscreen as its page is
            webPreferences: { sandbox: true, contextIsolation: true, nodeIntegration: false, webSecurity: true, offscreen: false },
          },
        }
      : { action: 'deny' },
  );
  const { id } = page;
  page.once('destroyed', () => ownGuard?.gone(id));
  page.on('did-create-window', (popup) => {
    ownGuard?.popup(id, popup.webContents.id);
    guard(popup.webContents);
  });
  const keep = (e: { url: string; preventDefault(): void }) => void (!showable(e.url) && e.preventDefault());
  page.on('will-navigate', keep);
  page.on('will-frame-navigate', keep);
  page.on('will-redirect', keep);
}

/** The web tab page with this id, which must be one the calling window holds. */
function ownPage(e: IpcMainInvokeEvent, origin: string, id: unknown): { ok: true; page: WebContents } | Fail<'bad_request'> {
  if (!fromWindow(e, origin)) return bad('not from the app window');
  if (typeof id !== 'number') return bad('id is a number');
  const page = tabPage(id);
  if (!page || hostOf(page) !== e.sender) return bad('not a page of this window');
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

/** The scale factor of the display a page's window is on. */
function scaleOf(page: unknown): number {
  const host = hostOf(page as WebContents);
  const win = host && BrowserWindow.fromWebContents(host);
  return win ? screen.getDisplayMatching(win.getBounds()).scaleFactor : screen.getPrimaryDisplay().scaleFactor;
}

/** The page's menu, over the window that shows it. */
function popup(page: WebContents, items: Item[]): void {
  const template = items.map((i) =>
    i === 'separator' ? { type: 'separator' as const } : { label: i.label, enabled: i.enabled ?? true, click: i.run },
  );
  const host = hostOf(page);
  const window = host ? BrowserWindow.fromWebContents(host) : null;
  Menu.buildFromTemplate(template).popup(window ? { window } : {});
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
  return image.isEmpty() ? { ok: false, code: 'unavailable', message: 'Blank page' } : { ok: true, png: image.toPNG().toString('base64') };
}

/** Whether the page is in the session `url` loads in for an agent on `node`: its machine's for a loopback address, else this Mac's own. */
const inSession = async (page: TabPage, url: string, node: string) => {
  const at = isLoopbackUrl(url) && machines ? await machines.route(OWN, node) : PARTITION;
  return (page as WebContents).session === session.fromPartition(at);
};

/** The machines' sessions, each with its guards: no permission, its requests kept to its machine, and its downloads saved as the own
 * one's are. */
function machineSessions(doors: DoorDeps, own: OwnGuard, downloads: (s: Electron.Session) => void): WebMachines {
  const guarded = new Set<string>();
  return new WebMachines({
    ...machineDeps(doors),
    listen: listenSocks,
    session: (partition) => {
      const s = session.fromPartition(partition);
      if (!guarded.has(partition)) {
        guarded.add(partition);
        noPermissions(s);
        keepSessionCookies(s.cookies);
        s.webRequest.onBeforeRequest((r, answer) => own.machine(r, answer));
        downloads(s);
      }
      return s;
    },
  });
}

/** The master this Mac's own home obeys, which alone is served this Mac's tabs: no other cluster's connection asks for them. Its
 * door is dialled back for a page's socket an agent opened there, and its node is where an agent's localhost is. */
const masterSide = (client: DaemonClient, doors: DoorDeps) => ({
  dial: async (id: string) => openDoor(await doorOf(doors, OWN), `/webtab?${new URLSearchParams({ back: id })}`),
  node: () => masterOf(client.hello)?.node ?? '',
});

/** The folder an agent may give its page files from: its worktree as the shell's own daemon connection says it, never as the agent does. */
const agentFiles = (client: DaemonClient, d: Pick<RootDeps<WebContents>, 'user' | 'away'>) => {
  const root = agentRoot({ ...d, worktreeOf: async (agent) => (await client.call('agent.get', { agent })).worktree?.path ?? null });
  return (page: unknown) => root(page as WebContents);
};

const clip = async () => {
  const items = await clipboard.read();
  const read = async (type: 'text/plain' | 'text/html') => {
    const item = items.find((i) => i.types.includes(type));
    return item ? (await item.getType(type)).text() : '';
  };
  return { text: await read('text/plain'), html: await read('text/html') };
};

type Window = {
  left: (by: Outside) => void;
  press: (to: { id: number }, p: Electron.InputEvent) => void;
  /** The id of the web tab page an input event of the window is for (a press where the window draws it, a key while its keys go
   * there), else null. */
  pageOf: (input: { type: string; x?: number; y?: number }) => number | null;
};

/** Follows the app window: `left` as the person presses or types in it, outside a web tab's page, or goes to another app, `press` each
 * of its input events, with the page it is for. */
function followWindow(w: WebContents, { left, press, pageOf }: Window): void {
  followHost(w, BrowserWindow.fromWebContents(w), (by, input) => !(input && pageOf(input) !== null) && left(by));
  w.on('input-event', (_e, p) => {
    const page = pageOf(p);
    press(page === null ? w : { id: page }, p);
  });
}

/** The person pressed something of the app over a web tab's page: the window's own press, taken for the page's until now. */
function pressedOver(w: WebContents, { tabs, chrome }: { tabs: WebTabs; chrome: ChromeFollower }): void {
  tabs.windowUsed('press');
  chrome.press(w, { type: 'mouseDown' }, { agent: false });
}

/** Tells the app window itself of its focus, as followFocus does. */
function followWindowFocus(w: WebContents): () => void {
  const win = BrowserWindow.fromWebContents(w);
  const tell = (n: ShellWebTabNotice) => void toPage(w, CHANNELS.webTabNotice, n);
  return win ? followFocus(win, ({ focused }) => tell({ kind: 'window_focus', focused })) : () => undefined;
}

/** What the window asks of a page it holds: a picture of it, an element marked in it, its DevTools. */
function handlePageTools(origin: string): void {
  const picker = new ElementPicker(origin, { page: tabPage, host: (page) => hostOf(page as WebContents) });
  ipcMain.handle(CHANNELS.capturePreview, (e, id) => capturePage(e, origin, id));
  ipcMain.handle(CHANNELS.pickElement, (e, id) => picker.pick(e, id));
  ipcMain.handle(CHANNELS.cancelPick, (e, id) => picker.cancel(e, id));
  ipcMain.handle(CHANNELS.webTabDevTools, (e, id) => {
    const page = ownPage(e, origin, id);
    if (!page.ok) return page;
    page.page.openDevTools({ mode: 'detach' });
    return { ok: true };
  });
}

/** The app window's calls on a web tab's page: its picture, an element the person picks in it (pick.ts), and which page shows each
 * tab, which the daemon is told with the page's endpoint (web-tabs.ts). Answers what the app menu's browser keys do. */
export function handlePreview(origin: string, client: DaemonClient, doors: DoorDeps): (act: WebAct, how: WebHow) => void {
  const pageOf = handleWebPaint(origin, {
    partition: attachIn,
    lockDown,
    guard,
    covered: (w) => w === window && pressedOver(w, { tabs, chrome }),
    composed: (page) => tabs.composed(page),
    leftAlone: (tab, act) => chrome.tabAct(tab, act),
  });
  handlePageTools(origin);
  let window: WebContents | null = null; // the app window that serves web tabs, which the daemon's notices go on to
  let tellFocus = () => {}; // tells that window whether it has the system's focus now
  const forward = (n: ShellWebTabNotice) => void toPage(window, CHANNELS.webTabNotice, n);
  const sizes = new TabSizes();
  const endpoints: PageEndpoints = new PageEndpoints({
    sized: (page, size) => sized(page as WebContents, size),
    astray: (page, url) => tabs.astray(page, url),
    clip,
    refusals: (page) => own.refused(page.id),
    files: agentFiles(client, { user: (page) => tabs.user(sizes.tabOf(page) ?? ''), away: (node) => all.away(OWN, node) }),
  });
  const own = new OwnGuard({ move: (id, url) => tabs.move(id, url) });
  ownGuard = own;
  const chrome = new ChromeFollower({
    acting: (p) => endpoints.acting(p) || tabs.watchInput(p),
    elsewhere: (tab) => tabs.elsewhere(tab),
    openTab: (tab, url) => forward({ kind: 'webtab_open_link', tab, url }),
    popup: (page, items) => popup(page as WebContents, items),
    openExternal: (url) => void shell.openExternal(url).catch(() => undefined),
    copyText: (text) => void clipboard.writeText(text).catch(() => undefined),
    bar: (tab, act) => forward({ kind: 'webtab_key', tab, act }),
  });
  toTab = (page, url) => {
    const tab = sizes.tabOf(page);
    if (tab) tabs.link(tab, url);
    return tab !== null;
  };
  const sized = async (page: WebContents, size: Size | null) => {
    const tab = sizes.tabOf(page);
    if (!tab) throw new Error('the page is not a tab now');
    await sizes.set(tab, { size });
    forward({ kind: 'webtab_size', tab, size });
  };
  const tabs: WebTabs = new WebTabs(origin, {
    page: tabPage,
    host: (page) => hostOf(page),
    endpoints,
    call: (method, params) => client.call(method, params),
    ...masterSide(client, doors),
    inSession,
    away: (node) => all.away(OWN, node),
    told: (page, on) => own.told(page.id, { away: !!on && all.away(on.cluster, on.node) }),
    forward,
    clip,
    view: (tab, view, by) => void (view ? sizes.view(tab, view, by) : sizes.release(tab)),
    shown: (tab, page) => {
      void sizes.show(tab, page as WebContents | null);
      chrome.shown(tab, page as WebContents | null);
    },
    scale: scaleOf,
  });
  ipcMain.handle(CHANNELS.webTabSize, (e, arg) => setSize({ e, origin, sizes, arg }));
  const save = saveInto(
    () => app.getPath('downloads'),
    (name, ok) => forward({ kind: 'webtab_download', name, ok }),
  );
  ipcMain.handle(CHANNELS.webDownloadShow, (e, name) =>
    showDownload({ e, origin, name, dir: app.getPath('downloads'), reveal: (p) => shell.showItemInFolder(p) }),
  );
  ipcMain.handle(CHANNELS.webDownloadsOpen, (e, arg) =>
    openDownloads({ e, origin, arg, dir: app.getPath('downloads'), open: (p) => void shell.openPath(p) }),
  );
  const downloads = (s: Electron.Session) =>
    s.on('will-download', (e, item, page) => {
      save(e, item);
      if (page && onlyDownloading(page, item)) BrowserWindow.fromWebContents(page)?.close();
    });
  noClientCertificate(app, (page) => page.session === session.defaultSession);
  const mine = session.fromPartition(PARTITION);
  noPermissions(mine);
  downloads(mine);
  keepSessionCookies(mine.cookies);
  mine.webRequest.onBeforeRequest((r, answer) => own.own(r, answer)); // no filter: its patterns cannot name 127.x
  const all = machineSessions(doors, own, downloads);
  machines = all;
  ipcMain.handle(CHANNELS.webRoute, (e, arg) => (fromWindow(e, origin) ? route(all, arg) : bad('not from the app window')));
  ipcMain.handle(CHANNELS.webTab, (e, arg) => tabs.show(e, arg));
  ipcMain.handle(CHANNELS.webTabsReady, (e) => {
    const said = tabs.ready(e);
    if (said.ok && window !== e.sender) {
      window = e.sender;
      const w = e.sender;
      tellFocus = followWindowFocus(w);
      followWindow(w, {
        left: (by) => tabs.windowUsed(by),
        press: (to, p) => chrome.press(to, p, { agent: false }),
        pageOf: (input) => pageOf(w, input),
      });
      w.once('destroyed', () => {
        if (window !== w) return;
        window = null;
        tabs.unready();
      });
    }
    if (said.ok) tellFocus();
    return said;
  });
  client.webTab.add((n) => tabs.notice(n));
  client.onState((st) => {
    if (st !== 'open') return tabs.forget();
    tabs.tellAll();
  });
  return (act, how) => {
    const win = BrowserWindow.getFocusedWindow()?.webContents;
    if (!win) return;
    if (win.id === window?.id && chrome.act(act, how)) return;
    windowAct(win, act);
  };
}

/** The clusters this Mac is in now: a left one's machine sessions go (web-machines.ts keep). */
export const keepMachines = (clusters: ReadonlySet<string>) => machines?.keep(clusters);

type ShellRoute = Awaited<ReturnType<NonNullable<ShellApi['webRoute']>>>;
type RunningInput = { id?: unknown; address?: unknown; port?: unknown };
const validRunning = (running: RunningInput, node: string) => {
  const validId = typeof running.id === 'string' && running.id.startsWith(`${node}/`);
  const validAddress = typeof running.address === 'string' && isIP(running.address) !== 0;
  const validPort = typeof running.port === 'number' && Number.isInteger(running.port) && running.port > 0 && running.port <= 65535;
  return validId && validAddress && validPort;
};

/** The partition a page on a cluster's machine loads in, and whether its last connection was refused as same network only. */
async function route(all: WebMachines, arg: unknown): Promise<ShellRoute> {
  const { cluster, node, running } = (arg ?? {}) as { cluster?: unknown; node?: unknown; running?: RunningInput };
  if (typeof cluster !== 'string' || typeof node !== 'string') return bad('a cluster and a node');
  if (running && !validRunning(running, node)) return bad('a recorded listener');
  try {
    const target = running as { id: string; address: string; port: number } | undefined;
    const partition = await all.route(cluster, node, target);
    return { ok: true, partition, sameNetworkOnly: all.sameNetworkOnly(cluster, node, target) };
  } catch (err) {
    return { ok: false, code: 'unavailable', message: err instanceof Error ? err.message : String(err) };
  }
}
