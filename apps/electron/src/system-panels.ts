// The calls that open one of macOS's own panels over the window: the folder chooser and the share menu.
import { BrowserWindow, dialog, ipcMain, ShareMenu } from 'electron';
import { chooseFolder, serveFolderPick } from '#src/folder-pick.ts';
import { serveShare } from '#src/share.ts';

export function servePanels(origin: string, live: () => BrowserWindow | null): void {
  serveFolderPick(ipcMain, origin, chooseFolder(dialog, live));
  serveShare(ipcMain, origin, {
    show(contents, url, at) {
      const window = BrowserWindow.fromWebContents(contents);
      if (window) new ShareMenu({ urls: [url] }).popup({ window, ...at });
    },
  });
}
