import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { TimeSegment } from '@handline/client';
import { timeLeft, timeView } from '#src/task-time.ts';
import { shortLength } from '#src/time.ts';

const seg = ({
  kind,
  from,
  to,
  text = '',
  on = kind === 'waiting' ? 'founder' : null,
}: {
  kind: TimeSegment['kind'];
  from: string;
  to: string;
  text?: string;
  on?: TimeSegment['on'];
}): TimeSegment => ({
  kind,
  on,
  text,
  task: null,
  from,
  to,
  seconds: (Date.parse(to) - Date.parse(from)) / 1000,
});

const segments = [
  seg({ kind: 'working', from: '2026-10-20T11:00:00Z', to: '2026-10-20T12:00:00Z' }),
  seg({ kind: 'queued', from: '2026-10-20T10:00:00Z', to: '2026-10-20T11:00:00Z', text: 'queued' }),
  seg({ kind: 'waiting', from: '2026-10-20T12:00:00Z', to: '2026-10-20T12:30:00Z', text: 'your turn' }),
  seg({ kind: 'working', from: '2026-10-20T12:30:00Z', to: '2026-10-20T14:30:00Z' }),
];
test('orders the segments by time and adds them up with their shares', () => {
  const v = timeView(segments);
  assert.deepEqual(
    v.rows.map((r) => r.kind),
    ['queued', 'working', 'waiting', 'working'],
  );
  assert.equal(v.seconds, 4.5 * 3600);
  assert.ok(Math.abs(v.rows.reduce((n, r) => n + r.share, 0) - 1) < 1e-9);
});
test('totals the kinds the task spent time in, working first', () => {
  assert.deepEqual(timeView(segments).totals, [
    { label: 'working', word: 'Doing', seconds: 3 * 3600 },
    { label: 'founder', word: 'Your turn', seconds: 1800 },
    { label: 'queued', word: 'Waiting to start', seconds: 3600 },
  ]);
});
test('a waiting stretch is worded by what it waits on, one total per kind of wait', () => {
  const at = (n: number) => `2026-10-20T${String(10 + n).padStart(2, '0')}:00:00Z`;
  const waits = (['founder', 'task', 'agent', 'account', null] as const).map((on, i) =>
    seg({ kind: 'waiting', from: at(i), to: at(i + 1), text: '', on }),
  );
  assert.deepEqual(
    timeView(waits).totals.map((t) => [t.label, t.word]),
    [
      ['founder', 'Your turn'],
      ['task', 'Waiting on a task'],
      ['agent', 'Waiting on an agent'],
      ['account', 'At a usage limit'],
      ['waiting', 'Waiting'],
    ],
  );
  assert.deepEqual(
    timeView(waits).rows.map((r) => r.text),
    ['your turn', 'waiting on a task', 'waiting on an agent', 'at a usage limit', 'waiting'],
  );
});
test('a wait says its own word; only a wait on a task or an agent keeps the daemon line that names it', () => {
  const at = (n: number) => `2026-10-20T${String(10 + n).padStart(2, '0')}:00:00Z`;
  const rows = timeView([
    seg({ kind: 'waiting', from: at(0), to: at(1), text: 'your turn', on: 'founder' }),
    seg({ kind: 'waiting', from: at(1), to: at(2), text: 'blocked by T7', on: 'task' }),
    seg({ kind: 'waiting', from: at(2), to: at(3), text: 'waiting on handline.a', on: 'agent' }),
    seg({ kind: 'waiting', from: at(3), to: at(4), text: 'wall', on: 'account' }),
  ]).rows;
  assert.deepEqual(
    rows.map((r) => r.text),
    ['your turn', 'blocked by T7', 'waiting on handline.a', 'at a usage limit'], // local-ref-ok
  );
});
test('words a stretch with no reason by its kind, and an empty task has nothing', () => {
  assert.equal(timeView(segments).rows[1].text, 'doing');
  assert.deepEqual(timeView([]), { rows: [], totals: [], seconds: 0 });
});

test('time left counts down to the end while the clock runs, and holds while it stands still', () => {
  const now = Date.parse('2026-12-20T10:00:00Z');
  const box = { length_s: 3600, end: '2026-12-20T09:58:00Z', left_s: null };
  assert.deepEqual(timeLeft(box, now), { left: -120, total: 3600 });
  assert.deepEqual(timeLeft({ ...box, left_s: 600 }, now), { left: 600, total: 3600 });
  assert.deepEqual(timeLeft({ ...box, end: null }, now), { left: 3600, total: 3600 });
});

test('a length is worded short, the same on the task page and the task list', () => {
  assert.equal(shortLength(30), '< 1m');
  assert.equal(shortLength(6000), '1h 40m');
});
