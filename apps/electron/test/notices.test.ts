import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import type { Event } from '@handline/client';
import { Desk, type Feed, type Ports } from '#src/desk.ts';
import type { HoldClock } from '#src/notices/hold.ts';
import {
  allowedKinds,
  batchText,
  noticeSettingsOf,
  shownAt,
  shownAtCalm,
  NOTICE_DEFAULTS,
  type NoticeSettings,
} from '#src/notices/schedule.ts';
import { NoticeStore, refusalOf } from '#src/notices/store.ts';

// The cases every implementation of the rule is checked against.
const vectors = JSON.parse(fs.readFileSync(new URL('../../../contract/notice-schedule.json', import.meta.url), 'utf8')) as {
  levels: { level: string; kinds?: string[]; allowed: string[] }[];
  shown: { name: string; settings: Record<string, unknown>; tz: string; t: string; want_shown_at: string }[];
  calm: { name: string; settings: Record<string, unknown>; tz: string; t: string; calm?: string; want_shown_at: string }[];
  batches: { counts: Record<string, number>; title: string; body: string }[];
};
const prefixOf = ([k, v]: [string, unknown]) => [`notice_${k}`, v];
const prefixed = (s: Record<string, unknown>) => {
  const keyed = Object.entries(s).map(prefixOf);
  return noticeSettingsOf(Object.fromEntries(keyed));
};

test('each level lets through the kinds the rule names', () => {
  for (const c of vectors.levels) {
    assert.deepEqual(allowedKinds(noticeSettingsOf({ notice_level: c.level, notice_kinds: c.kinds })), c.allowed, c.level);
  }
});

test('a notice is shown when the rule says, in the Mac zone', () => {
  for (const c of vectors.shown) {
    const got = new Date(shownAt(prefixed(c.settings), c.tz, Date.parse(c.t))).toISOString().replace('.000Z', 'Z');
    assert.equal(got, c.want_shown_at, c.name);
  }
});

test('a held notice is shown when every agent has stopped, unless that time is quiet, in the Mac zone', () => {
  for (const c of vectors.calm) {
    const calm = c.calm === undefined ? null : Date.parse(c.calm);
    const got = new Date(shownAtCalm(prefixed(c.settings), c.tz, { opened: Date.parse(c.t), calm })).toISOString().replace('.000Z', 'Z');
    assert.equal(got, c.want_shown_at, c.name);
  }
});

test('with every day quiet a notice is shown at once, not never', () => {
  const s = noticeSettingsOf({ notice_quiet_days: [0, 1, 2, 3, 4, 5, 6] });
  const t = Date.parse('2026-12-26T10:00:00Z');
  assert.equal(shownAt(s, 'UTC', t), t);
});

test('a batch says how many wait and of what', () => {
  for (const c of vectors.batches) assert.deepEqual(batchText(c.counts), { title: c.title, body: c.body });
});

test('settings take only valid keys and the rest are the defaults; a change is refused when a value is not one the rule knows', () => {
  assert.deepEqual(noticeSettingsOf(undefined), NOTICE_DEFAULTS);
  assert.deepEqual(
    noticeSettingsOf({
      notice_every: 50,
      notice_level: 'loud',
      notice_quiet_days: [9, 'x', 2, 2],
      notice_quiet_hours: { on: true, from: '25:00' },
    }),
    {
      ...NOTICE_DEFAULTS,
      notice_quiet_days: [2],
      notice_quiet_hours: { on: true, from: '22:00', to: '08:00' },
    },
  );
  assert.equal(refusalOf({ notice_every: 45, notice_level: 'custom' }), null);
  for (const bad of [
    null,
    [],
    { other: 1 },
    { notice_every: 50 },
    { notice_level: 'loud' },
    { notice_kinds: ['x'] },
    { notice_quiet_days: [7] },
    { notice_quiet_hours: { on: true, from: '9:00', to: '10:00' } },
  ]) {
    assert.equal(refusalOf(bad)?.ok, false, JSON.stringify(bad));
  }
});

test('the store keeps a change across a restart and starts at needs_me', () => {
  let kept: object = {};
  const file = { read: () => kept as never, write: (s: object) => void (kept = s) };
  assert.equal(new NoticeStore(file).get().notice_level, 'needs_me');
  new NoticeStore(file).set({ notice_every: 60, notice_quiet_days: [0] });
  const again = new NoticeStore(file).get();
  assert.equal(again.notice_every, 60);
  assert.deepEqual(again.notice_quiet_days, [0]);
  assert.equal(again.notice_level, 'needs_me');
});

// The desk with the rule: a fake clock, and a daemon that says what it likes.
function rig(settings: Partial<NoticeSettings>, start = '2026-12-26T10:00:00Z') {
  let now = Date.parse(start);
  const timers: { at: number; f: () => void; live: boolean }[] = [];
  const clock: HoldClock = {
    now: () => now,
    after: (ms, f) => {
      const t = { at: now + ms, f, live: true };
      timers.push(t);
      return () => void (t.live = false);
    },
  };
  const advance = (to: string) => {
    now = Date.parse(to);
    for (const t of timers.filter((x) => x.live && x.at <= now)) {
      t.live = false;
      t.f();
    }
  };
  let current = noticeSettingsOf(settings);
  const shown: string[] = [];
  const taken: string[] = [];
  let front = false;
  const ports: Ports = {
    setBadge: () => undefined,
    notify: (n) => void shown.push(`${n.id}: ${n.title} | ${n.body}`),
    withdraw: (id) => void taken.push(id),
    front: () => front,
    open: () => undefined,
  };
  let event: (e: Event) => void = () => undefined;
  let waiting = 0;
  let settled: { settled: boolean; settled_since: number | null } = { settled: false, settled_since: null };
  const feed = {
    state: 'open',
    onEvent: (f: (e: Event) => void) => {
      event = f;
      return () => undefined;
    },
    onGap: () => () => undefined,
    onState: () => () => undefined,
    subscribe: async () => undefined,
    call: async (method: string) => (method === 'settled.get' ? settled : { counts: { turn: waiting } }),
  };
  const desk = new Desk(feed as unknown as Feed, ports);
  desk.holdNotices({ settings: () => current, clock, tz: () => 'UTC' });
  const open = (id: string, kind: string) =>
    event({
      cursor: 1,
      topic: 'for_you',
      type: 'for_you.opened',
      at: '',
      actor: null,
      agent: 'a',
      title: null,
      target: null,
      data: { item: { kind: 'task', id }, count: 1, notice: { id: `task:${id}`, kind, title: `${kind} ${id}`, body: '', silent: false } },
    });
  const close = (id: string) =>
    event({
      cursor: 2,
      topic: 'for_you',
      type: 'for_you.closed',
      at: '',
      actor: null,
      agent: 'a',
      title: null,
      target: null,
      data: { count: 3, withdraw: `task:${id}` },
    });
  return {
    desk,
    shown,
    taken,
    open,
    close,
    advance,
    change: (s: Partial<NoticeSettings>) => {
      current = noticeSettingsOf({ ...current, ...s });
      desk.noticesChanged();
    },
    setFront: (f: boolean) => (front = f),
    setWaiting: (n: number) => (waiting = n),
    /** The daemon says whether every agent has stopped, and since when: an event, as the daemon sends it. */
    settle: (since: string | null) =>
      event({
        cursor: 3,
        topic: 'for_you',
        type: 'for_you.settled',
        at: '',
        actor: null,
        agent: null,
        title: null,
        target: null,
        data: { settled: since !== null, settled_since: since === null ? null : Math.floor(Date.parse(since) / 1000) },
      }),
    answer: (since: string | null) =>
      (settled = { settled: since !== null, settled_since: since === null ? null : Math.floor(Date.parse(since) / 1000) }),
  };
}

test('the desk shows an allowed notice at once and drops a kind the level holds back', async () => {
  const r = rig({});
  await r.desk.start();
  r.open('1', 'decide');
  r.open('2', 'done'); // needs_me: not done
  assert.deepEqual(r.shown, ['own|task:1: decide 1 | ']);
});

test('the desk holds notices to the slot, shows one batch in place, takes a closed item out, and says what is next', async () => {
  const r = rig({ notice_every: 60, notice_level: 'everything' });
  await r.desk.start();
  r.open('1', 'decide');
  r.open('2', 'decide');
  r.open('3', 'done');
  r.open('4', 'review');
  assert.deepEqual(r.shown, []);
  assert.deepEqual(r.desk.noticeNext(), { next_at: '2026-12-26T11:00:00.000Z', waiting: 4 });
  r.close('4');
  r.advance('2026-12-26T10:59:00Z');
  assert.deepEqual(r.shown, []);
  r.advance('2026-12-26T11:00:00Z');
  assert.deepEqual(r.shown, ['batch: 3 waiting | 2 Decide · 1 Done']);
  assert.deepEqual(r.desk.noticeNext().waiting, 0);
  r.open('5', 'decide');
  r.advance('2026-12-26T12:00:00Z');
  assert.equal(r.shown.at(-1), 'batch: 1 waiting | 1 Decide');
  // The batch goes when the person has nothing waiting any more.
  r.close('5');
  const before = r.taken.length;
  r.setWaiting(0);
  await r.desk.refresh();
  assert.deepEqual(r.taken.slice(before), ['batch']);
});

test('a settings change places the held notices again, and nothing is shown for one that no level lets through now', async () => {
  const r = rig({ notice_every: 180, notice_level: 'everything' });
  await r.desk.start();
  r.open('1', 'decide');
  r.open('2', 'done');
  r.change({ notice_level: 'needs_me' }); // done is no longer let through
  r.change({ notice_every: 0 }); // the rest is due now
  assert.deepEqual(r.shown, ['batch: 1 waiting | 1 Decide']);
});

test('a batch is not shown while a window is in front', async () => {
  const r = rig({ notice_every: 60 });
  await r.desk.start();
  r.open('1', 'decide');
  r.setFront(true);
  r.advance('2026-12-26T11:00:00Z');
  assert.deepEqual(r.shown, []);
});

test('an item replayed while it is held does not move its time, and one closed before the batch is not in it', async () => {
  const r = rig({ notice_every: 60 });
  await r.desk.start();
  r.open('1', 'decide');
  r.advance('2026-12-26T10:30:00Z');
  r.open('1', 'decide');
  r.open('2', 'allow');
  r.close('2');
  r.advance('2026-12-26T11:00:00Z');
  assert.deepEqual(r.shown, ['batch: 1 waiting | 1 Decide']);
});

test('a notice replayed after its batch went out is not held again, and one dropped by a new level can be held again when it comes back', async () => {
  const r = rig({ notice_every: 60, notice_level: 'everything' });
  await r.desk.start();
  r.open('1', 'decide');
  r.open('2', 'done');
  r.advance('2026-12-26T11:00:00Z');
  r.open('1', 'decide'); // the daemon sends it again after a reconnect
  r.advance('2026-12-26T12:00:00Z');
  assert.deepEqual(r.shown, ['batch: 2 waiting | 1 Decide · 1 Done']);
  r.open('3', 'done');
  r.change({ notice_level: 'needs_me' }); // done is dropped
  r.change({ notice_level: 'everything' });
  r.open('3', 'done');
  r.advance('2026-12-26T13:00:00Z');
  assert.equal(r.shown.at(-1), 'batch: 1 waiting | 1 Done');
});

test('held notices go out once every agent has stopped, not only at the slot; a busy agent holds them again', async () => {
  const r = rig({ notice_every: 60, notice_level: 'everything' });
  await r.desk.start();
  r.open('1', 'decide');
  r.open('2', 'done');
  r.advance('2026-12-26T10:10:00Z');
  r.settle('2026-12-26T10:05:00Z'); // still since 10:05, so settled for two minutes at 10:07: due already
  assert.deepEqual(r.shown, ['batch: 2 waiting | 1 Decide · 1 Done']);
  r.open('3', 'decide'); // opens while they are still stopped: goes out at once as its own batch
  assert.equal(r.shown.at(-1), 'batch: 1 waiting | 1 Decide');
  r.settle(null);
  r.open('4', 'decide'); // an agent is busy again: back to the slot
  r.advance('2026-12-26T10:30:00Z');
  assert.equal(r.shown.length, 2);
  r.advance('2026-12-26T11:00:00Z');
  assert.equal(r.shown.at(-1), 'batch: 1 waiting | 1 Decide');
  assert.equal(r.shown.length, 3);
});

test('a Mac that shows notices right away is unchanged by the agents stopping', async () => {
  const r = rig({ notice_every: 0, notice_level: 'everything' });
  await r.desk.start();
  r.settle('2026-12-26T09:00:00Z');
  r.open('1', 'decide');
  assert.deepEqual(r.shown, ['own|task:1: decide 1 | ']);
});

test('quiet hours win over the agents having stopped', async () => {
  const r = rig(
    { notice_every: 60, notice_level: 'everything', notice_quiet_hours: { on: true, from: '22:00', to: '08:00' } },
    '2026-12-26T22:10:00Z',
  );
  await r.desk.start();
  r.open('1', 'decide');
  r.settle('2026-12-26T22:11:00Z');
  r.advance('2026-12-26T23:30:00Z');
  assert.deepEqual(r.shown, []);
  r.advance('2026-12-27T08:00:00Z');
  assert.deepEqual(r.shown, ['batch: 1 waiting | 1 Decide']);
});

test('the answer a daemon gives when the Mac connects releases the batch too', async () => {
  const r = rig({ notice_every: 60, notice_level: 'everything' });
  r.answer('2026-12-26T09:00:00Z');
  await r.desk.start();
  r.open('1', 'decide');
  assert.deepEqual(r.shown, ['batch: 1 waiting | 1 Decide']);
});
