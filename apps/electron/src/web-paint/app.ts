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
import type { WebPaintNotice } from '#src/web-paint/types.ts';
import { CHANNELS } from '#src/bridge.ts';
import { leases } from '#src/debug-lease.ts';
import { toPage } from '#src/page-port/main.ts';
import { PaintCalls, type TabCtl } from '#src/web-paint/calls.ts';
import { PageInput } from '#src/web-paint/input.ts';
import { PaintTabs } from '#src/web-paint/tabs.ts';

export const FRAME_RATE = 60;

/** The web tab's rules (preview.ts): the partition a page may load in, the preferences it runs with, where it may go and open. */
export interface WebRules {
  partition(asked: string | undefined): string | null;
  lockDown(prefs: WebPreferences, partition: string): void;
  guard(page: WebContents, tab: (page: WebContents, url: string) => boolean): void;
}

/** Serves the window's calls on these tabs. */
export function handleWebPaint(origin: string, rules: WebRules): void {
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
    tell: (to, n) => toPage(to, CHANNELS.webPaintNotice, n),
    make: (tab, o) => {
      const ctl: TabCtl = makePage(tab, o, { rules, tabs, said: (n) => calls.said(tab, n), ended: (why) => calls.ended(tab, why, ctl) });
      return ctl;
    },
  });
  ipcMain.handle(CHANNELS.webPaint, (e, arg) => calls.act(e, arg));
  ipcMain.on(CHANNELS.webPaintInput, (e, tab, ev) => calls.input(e, tab, ev));
}

type Made = {
  rules: WebRules;
  tabs: PaintTabs<WebContents>;
  said: (n: WebPaintNotice) => void;
  ended: (why: string) => void;
};

/** The tab's offscreen page, at the scale of the display `from` is on. */
function makePage(
  tab: string,
  o: { url: string; width: number; height: number; partition: string; from: WebContents },
  { rules, tabs, said, ended }: Made,
): TabCtl {
  const shown = BrowserWindow.fromWebContents(o.from);
  const scale = shown ? screen.getDisplayMatching(shown.getBounds()).scaleFactor : screen.getPrimaryDisplay().scaleFactor;
  const webPreferences: WebPreferences = { offscreen: { useSharedTexture: true, deviceScaleFactor: scale }, backgroundThrottling: false };
  rules.lockDown(webPreferences, o.partition);
  const w = new BrowserWindow({ show: false, width: o.width, height: o.height, useContentSize: true, webPreferences });
  const page = w.webContents;
  page.setFrameRate(FRAME_RATE);
  rules.guard(page, (_p, url) => {
    said({ kind: 'open', tab, url }); // a new-tab link: the window opens it as a tab
    return true;
  });
  const input = new PageInput({
    sendInputEvent: (e) => page.sendInputEvent(e as unknown as Electron.MouseInputEvent),
    focus: () => page.focus(),
    command: (method, params) => page.debugger.sendCommand(method, params),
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
  for (const ev of ['did-navigate', 'did-navigate-in-page', 'page-title-updated', 'did-start-loading', 'did-stop-loading'] as const)
    page.on(ev as 'did-start-loading', tell);
  page.on('did-navigate', () => (favicon = null));
  page.on('page-favicon-updated', (_e, icons) => {
    favicon = icons[0] ?? null;
    tell();
  });
  page.on('cursor-changed', (_e, cursor) => said({ kind: 'cursor', tab, cursor }));
  page.on('context-menu', (_e, p) =>
    said({ kind: 'menu', tab, x: p.x, y: p.y, link: p.linkURL, selection: p.selectionText, editable: p.isEditable, media: p.mediaType }),
  );
  page.on('render-process-gone', (_e, d) => ended(d.reason));
  page.on('destroyed', () => ended('closed'));
  followDevTools(page, input, () => tabs.shower(tab));
  void page.loadURL(o.url).catch(() => undefined); // a page that fails to load says so in its own error page
  return {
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

/** The page's DevTools: drags it starts come back to input.ts, and its file chooser is the system's, opened over the window that
 * shows the page then. */
function followDevTools(page: WebContents, input: PageInput, shower: () => WebContents | null): void {
  try {
    leases.take(page); // shared with the agent's endpoint and the element pick; held while the page lives
  } catch {
    return; // another debugger has the page: drags and file choosers in it are not taken
  }
  page.debugger.on('message', (_e, method, params: { data?: unknown; mode?: string; backendNodeId?: number }) => {
    if (method === 'Input.dragIntercepted') input.dragged(params.data);
    if (method === 'Page.fileChooserOpened' && params.backendNodeId !== undefined)
      void choose(page, shower(), params).catch(() => undefined); // a window gone meanwhile: the page's input stays as it was
  });
  void input.start();
  void page.debugger
    .sendCommand('Page.enable')
    .then(() => page.debugger.sendCommand('Page.setInterceptFileChooserDialog', { enabled: true }))
    .catch(() => undefined);
}

async function choose(page: WebContents, shower: WebContents | null, p: { mode?: string; backendNodeId?: number }): Promise<void> {
  const parent = shower && !shower.isDestroyed() ? BrowserWindow.fromWebContents(shower) : null;
  const properties: ('openFile' | 'multiSelections')[] = p.mode === 'selectMultiple' ? ['openFile', 'multiSelections'] : ['openFile'];
  const picked =
    parent && !parent.isDestroyed() ? await dialog.showOpenDialog(parent, { properties }) : await dialog.showOpenDialog({ properties });
  if (picked.canceled || page.isDestroyed()) return;
  await page.debugger
    .sendCommand('DOM.setFileInputFiles', { files: picked.filePaths, backendNodeId: p.backendNodeId })
    .catch(() => undefined);
}
