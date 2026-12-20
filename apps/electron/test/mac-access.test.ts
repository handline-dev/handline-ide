import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { Sender } from '#src/bridge.ts';
import { MacAccess, type AccessDeps } from '#src/mac-access.ts';

const ORIGIN = 'http://127.0.0.1:5000';
const top: Sender = { senderFrame: { url: `${ORIGIN}/`, parent: null } };
const other: Sender = { senderFrame: { url: 'http://evil.example/', parent: null } };

function make(platform = 'darwin') {
  const calls: string[] = [];
  const d: AccessDeps = {
    platform,
    bundleId: 'dev.handline.app',
    granted: () => true,
    request: async (a) => void calls.push(`request ${a}`),
    run: async (file, args) => void calls.push([file, ...args].join(' ')),
    openExternal: async (url) => void calls.push(`open ${url}`),
  };
  return { m: new MacAccess(ORIGIN, d), calls };
}

test('read gives macOS answer per grant, none off a Mac, and refuses another page', () => {
  assert.deepEqual(make().m.read(top), { ok: true, access: { screen: true } });
  assert.deepEqual(make('linux').m.read(top), { ok: true, access: {} });
  assert.equal(make().m.read(other).ok, false);
});

test('screen fix forgets the old entry, asks again, then opens its pane', async () => {
  const { m, calls } = make();
  assert.deepEqual(await m.fix(top, { access: 'screen' }), { ok: true });
  assert.deepEqual(calls, [
    'tccutil reset ScreenCapture dev.handline.app',
    'request screen',
    'open x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture',
  ]);
});

test('notifications fix only opens its pane; an unknown grant is refused', async () => {
  const { m, calls } = make();
  await m.fix(top, { access: 'notifications' });
  assert.deepEqual(calls, ['open x-apple.systempreferences:com.apple.Notifications-Settings.extension']);
  assert.equal((await m.fix(top, { access: 'camera' })).ok, false);
  assert.equal((await m.fix(top, { access: 'accessibility' })).ok, false);
  assert.equal((await m.fix(other, { access: 'screen' })).ok, false);
});
