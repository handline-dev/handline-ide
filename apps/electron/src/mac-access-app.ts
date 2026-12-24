// The Mac access calls wired to Electron: macOS's own answers and requests, tccutil, and System Settings.
import { execFile } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { app, desktopCapturer, ipcMain, shell, systemPreferences } from 'electron';
import { CHANNELS } from '#src/bridge.ts';
import { MacAccess } from '#src/mac-access.ts';

/** Handline Computer Use, carried beside the app's own programs; null in a build that has none. */
const helperApp = (): string | null => {
  const dir = path.join(process.resourcesPath, 'bin', 'Handline Computer Use.app');
  return app.isPackaged && fs.existsSync(dir) ? dir : null;
};
const helperProgram = (dir: string) => path.join(dir, 'Contents', 'MacOS', 'handline-computer-use');

const exec = (file: string, args: string[]) =>
  new Promise<string>((resolve, reject) => execFile(file, args, { timeout: 5000 }, (err, out) => (err ? reject(err) : resolve(out))));

async function helperGrants(): Promise<Record<'screen' | 'accessibility', boolean> | null> {
  const dir = helperApp();
  if (!dir) return null;
  const said = JSON.parse(await exec(helperProgram(dir), ['--permission-status'])) as {
    accessibility?: string;
    screenshots?: string;
    sessionLocked?: boolean;
  };
  // Locked, macOS reports Accessibility as untrusted even when it is granted: no answer is better than a wrong one.
  if (said.sessionLocked) return null;
  return { accessibility: said.accessibility === 'granted', screen: said.screenshots === 'granted' };
}

async function openHelper(access: 'screen' | 'accessibility'): Promise<boolean> {
  const dir = helperApp();
  if (!dir) return false;
  await exec('open', ['-n', dir, '--args', '--permission', access]);
  return true;
}

export function handleMacAccess(origin: string): void {
  const access = new MacAccess(origin, {
    platform: process.platform,
    bundleId: app.isPackaged ? 'dev.handline.app' : null,
    helperGrants,
    openHelper,
    granted: () => systemPreferences.getMediaAccessStatus('screen') === 'granted',
    request: async () => void (await desktopCapturer.getSources({ types: ['screen'], thumbnailSize: { width: 1, height: 1 } })),
    run: (file, args) =>
      new Promise((resolve, reject) => execFile(file, args, { timeout: 5000 }, (err) => (err ? reject(err) : resolve()))),
    openExternal: (url) => shell.openExternal(url),
  });
  ipcMain.handle(CHANNELS.macAccess, (e) => access.read(e));
  ipcMain.handle(CHANNELS.fixMacAccess, (e, arg) => access.fix(e, arg));
}
