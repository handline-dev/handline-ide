import os from 'node:os';
import { app, Menu, type WebContents } from 'electron';
import { appMenu } from '#src/app-menu.ts';
import { CHANNELS } from '#src/bridge.ts';
import { sendCloseTabKey, sendReopenTabKey } from '#src/close-key.ts';
import type { WebAct } from '#src/web-chrome.ts';

/** The application menu: its Go entries open the window if it is closed, then send the page to their screen; Close Tab and Reopen Closed Tab send the page their keys; the browser keys go to `web` (preview.ts). */
export function setMenu(
  openWindow: () => Promise<void>,
  page: () => WebContents | undefined,
  web: (act: WebAct, how: { byKey: boolean }) => void,
): void {
  const mac = os.platform() === 'darwin';
  const go = (screen: string) => void openWindow().then(() => page()?.send(CHANNELS.navigate, { screen, id: '', event: 'menu' }));
  const template = appMenu({
    mac,
    dev: !app.isPackaged,
    go,
    closeTab: () => sendCloseTabKey(page(), mac),
    reopenTab: () => sendReopenTabKey(page(), mac),
    web,
  });
  Menu.setApplicationMenu(Menu.buildFromTemplate(template));
}
