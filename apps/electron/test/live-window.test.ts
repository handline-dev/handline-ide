import { test } from 'node:test';
import assert from 'node:assert/strict';
import { liveOf, openTo, type Window } from '#src/live-window.ts';
import { pagePorts } from '#src/page-port/main.ts';

let ids = 0;
const window = (sent: unknown[][] = []) => {
  let destroyed = false;
  const w: Window & { close(): void } = {
    isDestroyed: () => destroyed,
    webContents: { id: ++ids, isDestroyed: () => destroyed, once: () => undefined },
    close: () => (destroyed = true),
  };
  const port = { start: () => undefined, close: () => undefined, once: () => undefined };
  pagePorts.took(w.webContents, { ...port, postMessage: (m: { channel: string; args: unknown[] }) => sent.push([m.channel, ...m.args]) });
  return w;
};

test('liveOf gives the window while it lives and null once it closed', () => {
  const w = window();
  assert.equal(liveOf(w), w);
  w.close();
  assert.equal(liveOf(w), null);
  assert.equal(liveOf(null), null);
});

test('a notice clicked with the window closed opens a new one and navigates it', async () => {
  const sent: unknown[][] = [];
  let win = window();
  win.close();
  const nav = { screen: 'task', id: 'x', event: 'notice' };
  await openTo(
    async () => {
      win = window(sent);
    },
    () => liveOf(win),
    nav,
  );
  assert.deepEqual(sent, [['handline:navigate', nav]]);
  await openTo(
    async () => undefined,
    () => liveOf(win),
    null,
  );
  assert.equal(sent.length, 1);
});
