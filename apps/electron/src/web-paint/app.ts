// Web tabs drawn from offscreen pages, wired to Electron: each tab's page is a hidden offscreen window whose paints are shared
// textures (web-paint/tabs.ts), held to the web tab's rules (preview.ts), with its DevTools attached for the input sendInputEvent
// cannot give (input.ts) and for its file chooser.
import {
  BrowserWindow,
  dialog,
  ipcMain,
  screen,
  sharedTexture,
  type OffscreenSharedTexture,
  type SharedTextureImported,
  type WebContents,
  type WebPreferences,
} from 'electron';
import path from 'node:path';
import type { BrowserAct, WebPaintNotice } from '#src/web-paint/types.ts';
import { CHANNELS } from '#src/bridge.ts';
import { leases } from '#src/debug-lease.ts';
import { toPage } from '#src/page-port/main.ts';
import { zoomed } from '#src/web-chrome.ts';
import { PaintCalls, type TabCtl } from '#src/web-paint/calls.ts';
import { followPage } from '#src/web-paint/follow.ts';
import { apart, frameAt, framesOf } from '#src/web-paint/frames.ts';
import { PageInput } from '#src/web-paint/input.ts';
import { pageTakes } from '#src/web-paint/page-key.ts';
import { followSelects } from '#src/web-paint/select.ts';
import { PaintTabs } from '#src/web-paint/tabs.ts';

export const FRAME_RATE = 60;

/** The web tab's rules (preview.ts): the partition a page may load in, the preferences it runs with, where it may go and open, and what
 * a press over it or a key it left alone does. */
export interface WebRules {
  partition(asked: string | undefined): string | null;
  lockDown(prefs: WebPreferences, partition: string): void;
  guard(page: WebContents): void;
  /** A press in the window where it draws a page was its own: something of the app covers the page there. */
  covered(from: WebContents): void;
  /** The person's browser key, which the tab's page left alone. */
  leftAlone(tab: string, act: BrowserAct): void;
  /** The person composes letters in the page (Korean), which fires none of a key's events there. */
  composed(page: { id: number }): void;
}

/** Each tab's page by its id, with the window page that showed it last: the app window the page is part of, hidden or not. */
const pages = new Map<number, { page: WebContents; home: () => WebContents | null }>();
/** A web tab's page by its id; null for any other webContents. */
export const tabPage = (id: number): WebContents | null => pages.get(id)?.page ?? null;
/** The app window page a web tab's page is part of (shown there now or hidden behind another tab), or null. */
export const hostOf = (page: { id: number }): WebContents | null => pages.get(page.id)?.home() ?? null;

type PageOf = (to: WebContents, input: { type: string; x?: number; y?: number }) => number | null;

/** Serves the window's calls on these tabs; answers the id of the page an input event of an app window is for, if any (calls.ts). */
export function handleWebPaint(origin: string, rules: WebRules): PageOf {
  const tabs = new PaintTabs<WebContents>({
    import: (texture) => {
      const t = texture as OffscreenSharedTexture;
      return sharedTexture.importSharedTexture({ textureInfo: t.textureInfo, allReferencesReleased: () => t.release() });
    },
    send: (to, frame, tab) =>
      sharedTexture.sendSharedTexture({ frame: to.mainFrame, importedSharedTexture: frame as SharedTextureImported }, tab),
  });
  const calls: PaintCalls<WebContents> = new PaintCalls(origin, tabs, {
    partition: rules.partition,
    covered: rules.covered,
    composed: rules.composed,
    tell: (to, n) => toPage(to, CHANNELS.webPaintNotice, n),
    make: (tab, o) => {
      const ctl: TabCtl = makePage(tab, o, {
        rules,
        tabs,
        home: () => calls.home(tab),
        said: (n) => calls.said(tab, n),
        ended: (why) => calls.ended(tab, why, ctl),
      });
      return ctl;
    },
  });
  ipcMain.handle(CHANNELS.webPaint, (e, arg) => calls.act(e, arg));
  ipcMain.on(CHANNELS.webPaintInput, (e, tab, ev) => calls.input(e, tab, ev));
  return (to, input) => calls.pageOf(to, input);
}

type Made = {
  rules: WebRules;
  tabs: PaintTabs<WebContents>;
  home: () => WebContents | null;
  said: (n: WebPaintNotice) => void;
  ended: (why: string) => void;
};

/** The tab's offscreen page, at the scale of the display `from` is on. */
function makePage(
  tab: string,
  o: { url: string; width: number; height: number; partition: string; from: WebContents },
  { rules, tabs, home, said, ended }: Made,
): TabCtl {
  const shown = BrowserWindow.fromWebContents(o.from);
  const scale = shown ? screen.getDisplayMatching(shown.getBounds()).scaleFactor : screen.getPrimaryDisplay().scaleFactor;
  const webPreferences: WebPreferences = { offscreen: { useSharedTexture: true, deviceScaleFactor: scale }, backgroundThrottling: false };
  rules.lockDown(webPreferences, o.partition);
  webPreferences.preload = path.join(import.meta.dirname, 'select-preload.cjs'); // the page's dropdowns, and nothing else
  webPreferences.nodeIntegrationInSubFrames = true; // that script in its frames too: it gives them no Node, which is off
  const w = new BrowserWindow({ show: false, width: o.width, height: o.height, useContentSize: true, webPreferences });
  const page = w.webContents;
  const { id } = page;
  pages.set(id, { page, home });
  page.setFrameRate(FRAME_RATE);
  rules.guard(page);
  const input = new PageInput({
    sendInputEvent: (e) => page.sendInputEvent(e as unknown as Electron.MouseInputEvent),
    focus: () => page.focus(),
    debuggerAttached: () => page.debugger.isAttached(),
    zoomFactor: () => page.getZoomFactor(),
    command: (method, params, session) => framesOf(page).ask(method, params, session),
    frameAt: (at) => frameAt(page, at, page.getZoomFactor()),
    typesApart: () => apart(page.focusedFrame),
    typedApart: () => page.emit('before-input-event', { preventDefault: () => undefined }, { type: 'keyDown' }),
    takes: (send) => pageTakes(page.focusedFrame ?? page.mainFrame, send),
    leftAlone: (act) => rules.leftAlone(tab, act),
  });
  const state = (): Extract<WebPaintNotice, { kind: 'state' }> => ({
    kind: 'state',
    tab,
    url: page.getURL(),
    title: page.getTitle(),
    canBack: page.navigationHistory.canGoBack(),
    canForward: page.navigationHistory.canGoForward(),
    loading: page.isLoading(),
    favicon,
  });
  let favicon: string | null = null;
  const tell = () => said(state());
  page.on('paint', (e) => {
    if (e.texture) tabs.paint(tab, e.texture);
  });
  page.on('context-menu', () => input.released());
  followPage(tab, page, said);
  for (const ev of ['did-navigate', 'did-navigate-in-page', 'did-start-loading', 'did-stop-loading'] as const)
    page.on(ev as 'did-start-loading', tell);
  page.on('did-navigate', () => (favicon = null));
  page.on('page-favicon-updated', (_e, icons) => {
    favicon = icons[0] ?? null;
    tell();
  });
  page.on('render-process-gone', (_e, d) => ended(d.reason));
  page.on('destroyed', () => {
    pages.delete(id);
    ended('closed');
  });
  const choose = followSelects(tab, page, said);
  followDevTools(page, input, home);
  void page.loadURL(o.url).catch(() => undefined); // a page that fails to load says so (followPage)
  return {
    id,
    act: (a) => {
      if (a.act === 'find') page.findInPage(a.text, { forward: a.forward, findNext: a.fresh });
      else if (a.act === 'stopFind') page.stopFindInPage('clearSelection');
      else if (a.act === 'edit') page[a.edit]();
      else if (a.act === 'zoom') page.setZoomLevel(zoomed(page.getZoomLevel(), `zoom-${a.to}`));
      else choose(a.index);
    },
    page: {
      isDestroyed: () => w.isDestroyed(),
      startPainting: () => page.startPainting(),
      stopPainting: () => page.stopPainting(),
      setSize: (width, height) => w.setContentSize(width, height),
      close: () => w.destroy(),
    },
    input: (e) => void input.give(e),
    state,
    go: (to) => {
      const h = page.navigationHistory;
      if (to === 'back') h.goBack();
      else if (to === 'forward') h.goForward();
      else if (to === 'reload') page.reload();
      else page.stop();
    },
    load: (url) => void page.loadURL(url).catch(() => undefined),
  };
}

/** The page's DevTools: drags it starts come back to input.ts, and its file chooser is the system's, opened over the window that shows
 * the page then. */
function followDevTools(page: WebContents, input: PageInput, home: () => WebContents | null): void {
  try {
    leases.take(page); // shared with the agent's endpoint and the element pick; held while the page lives
  } catch {
    return; // another debugger has the page: drags and file choosers in it are not taken
  }
  type Params = { data?: unknown; mode?: string; backendNodeId?: number };
  page.debugger.on('message', (_e, method, params: Params) => {
    if (method === 'Input.dragIntercepted') input.dragged(params.data);
    if (method === 'Page.fileChooserOpened' && params.backendNodeId !== undefined)
      void chooseFile(page, home(), params).catch(() => undefined); // a window gone meanwhile: the page's input stays as it was
  });
  void input.start();
  void page.debugger
    .sendCommand('Page.enable')
    .then(() => page.debugger.sendCommand('Page.setInterceptFileChooserDialog', { enabled: true }))
    .catch(() => undefined);
}

async function chooseFile(page: WebContents, home: WebContents | null, p: { mode?: string; backendNodeId?: number }): Promise<void> {
  const parent = home && !home.isDestroyed() ? BrowserWindow.fromWebContents(home) : null;
  const properties: ('openFile' | 'multiSelections')[] = p.mode === 'selectMultiple' ? ['openFile', 'multiSelections'] : ['openFile'];
  const picked =
    parent && !parent.isDestroyed() ? await dialog.showOpenDialog(parent, { properties }) : await dialog.showOpenDialog({ properties });
  if (picked.canceled || page.isDestroyed()) return;
  await page.debugger
    .sendCommand('DOM.setFileInputFiles', { files: picked.filePaths, backendNodeId: p.backendNodeId })
    .catch(() => undefined);
}
