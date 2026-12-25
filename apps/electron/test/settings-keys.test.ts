import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type PAGE_SETTINGS } from '@handline/app-core/shared';
import { Settings, type Sender } from '#src/bridge.ts';

const ORIGIN = 'http://127.0.0.1:1';
const window: Sender = { senderFrame: { url: `${ORIGIN}/`, parent: null } };

test('the notice and keep-awake changes the Settings page writes pass the shell bridge', async () => {
  const sent: unknown[] = [];
  const s = new Settings(ORIGIN, {
    get: async () => ({}) as never,
    set: async (c) => {
      sent.push(c);
      return { accepted: true } as never;
    },
  });
  const changes: { key: (typeof PAGE_SETTINGS)[number]; value?: unknown; reset?: true }[] = [
    { key: 'push_sound', value: false },
    { key: 'push_sound', reset: true },
    { key: 'keep_awake', value: 'on' },
  ];
  for (const c of changes) assert.deepEqual(await s.set(window, c), { ok: true, result: { accepted: true } }, JSON.stringify(c));
  assert.equal(sent.length, changes.length);
});
