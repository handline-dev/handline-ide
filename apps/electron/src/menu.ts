import os from 'node:os';
import { app, ipcMain, Menu, type WebContents } from 'electron';
import { appMenu, modeSaid, type AppMode } from '#src/app-menu.ts';
import { CHANNELS } from '#src/bridge.ts';
import { toPage } from '#src/page-port/main.ts';
import { sendCloseTabKey, sendReopenTabKey } from '#src/close-key.ts';
import type { WebAct } from '#src/web-chrome.ts';

/** The application menu: its Go entries open the window if it is closed, then send the page to their screen, and View's IDE and Town to
 * that mode; Close Tab and Reopen Closed Tab send the page their keys; the browser keys go to `web` (preview.ts). The mode View checks is
 * the one the page last said (appMode), and the menu is built again on each. */
export function setMenu({
  origin,
  openWindow,
  page,
  web,
}: {
  origin: string;
  openWindow: () => Promise<void>;
  page: () => WebContents | undefined;
  web: (act: WebAct, how: { byKey: boolean }) => void;
}): void {
  const mac = os.platform() === 'darwin';
  const send = (screen: string, id: string) =>
    void openWindow().then(() => toPage(page(), CHANNELS.navigate, { screen, id, event: 'menu' }));
  let now: AppMode | null = null;
  const build = (mode: AppMode | null) => {
    now = mode;
    const template = appMenu({
      mac,
      dev: !app.isPackaged,
      go: (screen) => send(screen, ''),
      // A click flips a checkbox by itself: the menu is built again with the mode as it is, and once more when the page says it moved.
      switchMode: (m) => {
        build(now);
        send('mode', m);
      },
      mode,
      closeTab: () => sendCloseTabKey(page(), mac),
      reopenTab: () => sendReopenTabKey(page(), mac),
      web,
    });
    Menu.setApplicationMenu(Menu.buildFromTemplate(template));
  };
  build(null);
  ipcMain.handle(CHANNELS.appMode, (e, arg) => modeSaid({ e, origin, arg, apply: build }));
}
