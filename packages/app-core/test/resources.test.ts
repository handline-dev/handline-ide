import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { Resources } from '@handline/client';
import { bytesText } from '#src/amounts.ts';
import { useRows } from '#src/resources.ts';

const GB = 2 ** 30;
const res = (agents: Resources['agents'] = {}): Resources => ({
  at: '2026-10-19T00:00:00Z',
  agents,
  start_hold: null,
  machine: { disk_free_bytes: 3.6 * GB, disk_total_bytes: 500 * GB },
});

test('bytes read as the shortest figure', () => {
  assert.deepEqual([3.6 * GB, 120 * GB, 420 * 2 ** 20].map(bytesText), ['3.6 GB', '120 GB', '420 MB']);
});

test('agents are heaviest first', () => {
  const { rows } = useRows(
    res({
      a: { cpu_pct: 1, rss_bytes: 100 * 2 ** 20 },
      b: { cpu_pct: 95, rss_bytes: 400 * 2 ** 20 },
      c: { cpu_pct: 1, rss_bytes: 300 * 2 ** 20 },
    }),
  );
  assert.deepEqual(
    rows.map((r) => r.agent),
    ['b', 'c', 'a'],
  );
});
