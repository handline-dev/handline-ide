import { test } from 'node:test';
import assert from 'node:assert/strict';
import { DEFAULT_LIMITS } from '@handline/app-core/devices';
import { type PageSettings } from '@handline/app-core/shared';
import { Settings, type Sender } from '#src/bridge.ts';

const ORIGIN = 'http://127.0.0.1:1';
const window: Sender = { senderFrame: { url: `${ORIGIN}/`, parent: null } };

test('the idle close and machine limit changes the Settings page writes pass the shell bridge', async () => {
  const sent: unknown[] = [];
  const s = new Settings(ORIGIN, {
    get: async () => ({}) as never,
    set: async (c) => {
      sent.push(c);
      return { accepted: true } as never;
    },
  });
  const changes: { key: keyof PageSettings; value?: unknown; reset?: true }[] = [
    { key: 'park_timeout_s', value: 0 },
    ...(['host_active_cap', 'load_per_core_pct', 'ram_free_min_pct'] as const).map((key) => ({ key, reset: true as const })),
    ...Object.keys(DEFAULT_LIMITS).map((key) => ({ key: key as keyof PageSettings, value: 1 })),
    { key: 'keep_awake', value: 'on' },
  ];
  for (const c of changes) assert.deepEqual(await s.set(window, c), { ok: true, result: { accepted: true } }, JSON.stringify(c));
  assert.equal(sent.length, changes.length);
});
