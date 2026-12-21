// The shell's openIn, openInApps, openPath and openFile calls wired to the machine's own pieces.
import { execFile } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { app, ipcMain, shell } from 'electron';
import type { DaemonClient } from '@handline/client';
import { CHANNELS } from '#src/bridge.ts';
import { gitView, scratch } from '#src/git-view.ts';
import { OpenIn } from '#src/open-in.ts';
import { Opener } from '#src/open.ts';

/** openIn and openInApps with the machine's own pieces: the shell's founder connection for the folder and the tmux command, and /usr/bin/open through execFile. */
export function handleOpenIn(origin: string, client: DaemonClient, tmp: string): void {
  const openIn = new OpenIn(origin, {
    platform: process.platform,
    home: os.homedir(),
    tmp,
    worktreeOf: async (agent) => (await client.call('agent.get', { agent })).worktree?.path ?? null,
    attachOf: async (agent) => (await client.call('terminal.open', { agent })).attach?.argv ?? null,
    exec: (file, args) => new Promise((resolve, reject) => execFile(file, args, (err) => (err ? reject(err) : resolve()))),
    exists: (p) =>
      fs.promises.access(p).then(
        () => true,
        () => false,
      ),
    ...(app.isPackaged && { toolsDir: path.join(process.resourcesPath, 'bin') }),
    later: (fn, ms) => void setTimeout(fn, ms).unref(),
  });
  ipcMain.handle(CHANNELS.openIn, (e, arg) => openIn.open(e, arg));
  ipcMain.handle(CHANNELS.openInApps, (e) => openIn.apps(e));
}

/** openPath and openFile. The worktree of an agent comes from the shell's own daemon connection, never from the page. */
export function handleOpen(origin: string, client: DaemonClient, tmp: string): void {
  const opener = new Opener(origin, {
    worktreeOf: async (agent) => (await client.call('agent.get', { agent })).worktree?.path ?? null,
    open: (p) => shell.openPath(p),
    reveal: (p) => shell.showItemInFolder(p),
    git: gitView,
    openExternal: (url) => shell.openExternal(url),
    scratch: (name, bytes, how) => scratch(tmp, { name, bytes, ...how }),
  });
  ipcMain.handle(CHANNELS.openPath, (e, arg) => opener.openPath(e, arg));
  ipcMain.handle(CHANNELS.openFile, (e, arg) => opener.openFile(e, arg));
}
