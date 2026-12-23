import os from 'node:os';
import path from 'node:path';
import { app, ipcMain, Menu, shell, type WebContents } from 'electron';
import { appMenu, modeSaid, webTabSaid, type AppMode } from '#src/app-menu.ts';
import { CHANNELS } from '#src/bridge.ts';
import { toPage } from '#src/page-port/main.ts';
import { sendCloseTabKey, sendReopenTabKey } from '#src/close-key.ts';
import type { WebAct, WebHow } from '#src/web-chrome.ts';

/** The application menu: its Go entries open the window if it is closed, then send the page to their screen, and View's IDE and Town to
 * that mode; Close Tab and Reopen Closed Tab send the page their keys; the browser keys go to `web` (preview.ts). The mode View checks and
 * the web tab with the keys are what the page last said (appMode, webTabFocus), and the menu is built again on each. */
export function setMenu({
  origin,
  openWindow,
  page,
  web,
}: {
  origin: string;
  openWindow: () => Promise<void>;
  page: () => WebContents | undefined;
  web: (act: WebAct, how: WebHow) => void;
}): void {
  const mac = os.platform() === 'darwin';
  const send = (screen: string, id: string) =>
    void openWindow().then(() => toPage(page(), CHANNELS.navigate, { screen, id, event: 'menu' }));
  let now: { mode: AppMode | null; focused: string | null } = { mode: null, focused: null };
  const build = (said: Partial<typeof now> = {}) => {
    now = { ...now, ...said };
    const { mode, focused } = now;
    const template = appMenu({
      mac,
      dev: !app.isPackaged,
      go: (screen) => send(screen, ''),
      // A click flips a checkbox by itself: the menu is built again with the mode as it is, and once more when the page says it moved.
      switchMode: (m) => {
        build();
        send('mode', m);
      },
      mode,
      closeTab: () => sendCloseTabKey(page(), mac),
      reopenTab: () => sendReopenTabKey(page(), mac),
      web: (act, how) => web(act, { ...how, focused }),
      webTab: focused !== null,
      licenses: () => void shell.openPath(path.join(process.resourcesPath, 'licenses', 'THIRD-PARTY-NOTICES.txt')),
      reloadWindow: () => page()?.reload(),
    });
    Menu.setApplicationMenu(Menu.buildFromTemplate(template));
  };
  build();
  ipcMain.handle(CHANNELS.appMode, (e, arg) => modeSaid({ e, origin, arg, apply: (mode) => build({ mode }) }));
  ipcMain.handle(CHANNELS.webTabFocus, (e, arg) => webTabSaid({ e, origin, arg, apply: (tab) => build({ focused: tab }) }));
}
