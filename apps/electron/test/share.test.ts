import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { WebContents } from 'electron';
import { makeApi, type Ipc } from '#src/api.ts';
import { Share } from '#src/share.ts';

const ORIGIN = 'http://127.0.0.1:17443';
const from = (url: string) => ({
  senderFrame: { url, parent: null },
  sender: { getZoomFactor: () => 1.5 } as unknown as WebContents,
});

test('the share menu opens for a link from the window only, at the page place scaled by its zoom', () => {
  const shown: unknown[] = [];
  const share = new Share(ORIGIN, { show: (_c, url, at) => void shown.push([url, at.x, at.y]) });
  const arg = { url: 'handline://pair?code=1', at: { x: 10, y: 21 } };
  assert.equal(share.link(from('https://example.com/'), arg).ok, false);
  assert.equal(share.link(from(`${ORIGIN}/`), { ...arg, url: 'file:///etc/hosts' }).ok, false);
  assert.equal(share.link(from(`${ORIGIN}/`), { url: arg.url }).ok, false);
  assert.deepEqual(shown, []);
  assert.deepEqual(share.link(from(`${ORIGIN}/`), arg), { ok: true });
  assert.deepEqual(shown, [['handline://pair?code=1', 15, 32]]);
});

test('only a Mac shell gives the page shareLink', () => {
  const ipc: Ipc = { invoke: async () => ({ ok: true }), on: () => undefined };
  assert.equal(makeApi(ipc).shareLink, undefined);
  assert.equal(typeof makeApi(ipc, { mac: true }).shareLink, 'function');
});
