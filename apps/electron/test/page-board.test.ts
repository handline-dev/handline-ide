import { after, test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import type { BrowserWindow } from 'electron';
import { pageBoard } from '#src/page-board.ts';
import { protectedDir } from '#src/pair.ts';

const user = fs.mkdtempSync(path.join(os.tmpdir(), 'page-board-'));
const homedir = os.homedir;
os.homedir = () => user;
after(() => {
  os.homedir = homedir;
  fs.rmSync(user, { recursive: true, force: true });
});

test('a load whose place the page’s own reload took is made again, so a Leave never stays on the cluster left', async () => {
  const home = path.join(user, '.handline');
  const file = path.join(protectedDir(user, home), 'master', 'credential');
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, JSON.stringify({ master: 'mini.tail1.ts.net:7443', fp: '', token: 't', device: 'd' }));
  const url = (d: string, w: string) => `http://127.0.0.1:1/?daemon=${encodeURIComponent(d)}&window=${w}`;
  const own = 'ws://127.0.0.1:7443/rpc';
  const win = (reloads: number) => {
    const loads: string[] = [];
    let at = '';
    const w = {
      isDestroyed: () => false,
      webContents: { getURL: () => at },
      loadURL: async (u: string) => {
        loads.push(u);
        if (loads.length > 1 && reloads-- > 0) return; // the page's own reload won: it stays where it was, and the load resolves
        at = u;
      },
    } as unknown as BrowserWindow;
    return { w, loads };
  };
  const main = win(1);
  const extra = win(0);
  const board = pageBoard({ home, own, url });
  await board.load(main.w);
  await board.load(extra.w, 'w2');
  fs.rmSync(file);
  const windows: [string, BrowserWindow][] = [
    ['main', main.w],
    ['w2', extra.w],
  ];
  assert.equal(board.follow(windows), true);
  await new Promise((r) => setImmediate(r));
  const mini = 'ws://mini.tail1.ts.net:7443/rpc';
  assert.deepEqual(main.loads, [url(mini, 'main'), url(own, 'main'), url(own, 'main')]);
  assert.deepEqual(extra.loads, [url(mini, 'w2'), url(own, 'w2')]);
  assert.equal(board.follow(windows), false);
});

test('a move of board loads every open window on its own window id, and a closed one is skipped', async () => {
  const home = path.join(user, '.handline-b');
  const url = (d: string, window: string) => `http://127.0.0.1:1/?daemon=${encodeURIComponent(d)}&window=${window}`;
  const own = 'ws://127.0.0.1:7443/rpc';
  const loads: string[] = [];
  const win = (destroyed = false) => {
    let at = '';
    return {
      isDestroyed: () => destroyed,
      webContents: { getURL: () => at },
      loadURL: async (u: string) => {
        loads.push(u);
        at = u;
      },
    } as unknown as BrowserWindow;
  };
  const board = pageBoard({ home, own, url });
  await board.load(win(), 'main');
  const file = path.join(protectedDir(user, home), 'master', 'credential');
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, JSON.stringify({ master: 'mini.tail1.ts.net:7443', fp: '', token: 't', device: 'd' }));
  assert.equal(
    board.follow([
      ['main', win()],
      ['w2', win()],
      ['w3', win(true)],
    ]),
    true,
  );
  await new Promise((r) => setImmediate(r));
  const master = 'ws://mini.tail1.ts.net:7443/rpc';
  assert.deepEqual(loads.slice(1).sort(), [url(master, 'main'), url(master, 'w2')]);
});
