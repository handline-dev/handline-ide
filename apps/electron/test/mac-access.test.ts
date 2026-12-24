import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { Sender } from '#src/bridge.ts';
import { MacAccess, type AccessDeps } from '#src/mac-access.ts';

const ORIGIN = 'http://127.0.0.1:5000';
const top: Sender = { senderFrame: { url: `${ORIGIN}/`, parent: null } };
const other: Sender = { senderFrame: { url: 'http://evil.example/', parent: null } };

function make(platform = 'darwin', helper: Record<'screen' | 'accessibility', boolean> | null = null) {
  const calls: string[] = [];
  const d: AccessDeps = {
    platform,
    bundleId: 'dev.handline.app',
    helperGrants: async () => helper,
    openHelper: async (a) => {
      calls.push(`helper ${a}`);
      return helper !== null;
    },
    granted: () => true,
    request: async (a) => void calls.push(`request ${a}`),
    run: async (file, args) => void calls.push([file, ...args].join(' ')),
    openExternal: async (url) => void calls.push(`open ${url}`),
  };
  return { m: new MacAccess(ORIGIN, d), calls };
}

test('read gives the helper grants, this app screen without a helper, none off a Mac, and refuses another page', async () => {
  assert.deepEqual(await make('darwin', { screen: false, accessibility: true }).m.read(top), {
    ok: true,
    access: { screen: false, accessibility: true },
  });
  assert.deepEqual(await make().m.read(top), { ok: true, access: { screen: true } });
  assert.deepEqual(await make('linux').m.read(top), { ok: true, access: {} });
  assert.equal((await make().m.read(other)).ok, false);
});

test('fix opens the helper window for a helper grant, and refuses accessibility without a helper', async () => {
  const { m, calls } = make('darwin', { screen: true, accessibility: true });
  assert.deepEqual(await m.fix(top, { access: 'accessibility' }), { ok: true });
  assert.deepEqual(await m.fix(top, { access: 'screen' }), { ok: true });
  assert.deepEqual(calls, ['helper accessibility', 'helper screen']);
  assert.equal((await make().m.fix(top, { access: 'accessibility' })).ok, false);
});

test('screen fix forgets the old entry, asks again, then opens its pane', async () => {
  const { m, calls } = make();
  assert.deepEqual(await m.fix(top, { access: 'screen' }), { ok: true });
  assert.deepEqual(calls, [
    'helper screen',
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
  assert.equal((await m.fix(other, { access: 'screen' })).ok, false);
});
