// The Mac access calls wired to Electron: macOS's own answers and requests, tccutil, and System Settings.
import { execFile } from 'node:child_process';
import { app, desktopCapturer, ipcMain, shell, systemPreferences } from 'electron';
import { CHANNELS } from '#src/bridge.ts';
import { MacAccess } from '#src/mac-access.ts';

export function handleMacAccess(origin: string): void {
  const access = new MacAccess(origin, {
    platform: process.platform,
    bundleId: app.isPackaged ? 'dev.handline.app' : null,
    granted: (a) =>
      a === 'screen'
        ? systemPreferences.getMediaAccessStatus('screen') === 'granted'
        : systemPreferences.isTrustedAccessibilityClient(false),
    request: async (a) => {
      if (a === 'screen') await desktopCapturer.getSources({ types: ['screen'], thumbnailSize: { width: 1, height: 1 } });
      else systemPreferences.isTrustedAccessibilityClient(true);
    },
    run: (file, args) =>
      new Promise((resolve, reject) => execFile(file, args, { timeout: 5000 }, (err) => (err ? reject(err) : resolve()))),
    openExternal: (url) => shell.openExternal(url),
  });
  ipcMain.handle(CHANNELS.macAccess, (e) => access.read(e));
  ipcMain.handle(CHANNELS.fixMacAccess, (e, arg) => access.fix(e, arg));
}
