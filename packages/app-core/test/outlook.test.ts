import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import type { Outlook } from '@handline/client';
import {
  axisTicks,
  poolRunsOut,
  resetAfter,
  costByAgent,
  guessLine,
  stopTime,
  unusedAtResets,
  unusedLine,
  weekResets,
  unusedAmount,
} from '#src/outlook.ts';

describe('unusedLine', () => {
  const at = '2026-11-30T09:00:00';
  it('says the loss in percent and plan money at the reset from 10% up', () => {
    assert.equal(unusedLine({ at, unused_pct: 71.4, unused_usd: 3.281 }, '5d 7h'), '$3.28 unused in 5d 7h');
    assert.equal(unusedLine({ at, unused_pct: 10, unused_usd: null }, '5d 7h'), '10% unused in 5d 7h');
  });
  it('is quiet under 10% and with no guess', () => {
    assert.equal(unusedLine({ at, unused_pct: 9.9, unused_usd: 1 }, '1h'), null);
    assert.equal(unusedLine(null, '1h'), null);
  });
});

const p = (at: string, left_pct: number | null) => ({ at, left_pct });

describe('guessLine', () => {
  it('starts at the last recorded point so the guess joins the recorded line', () => {
    const past = [p('2026-10-26T10:00:00Z', 80), p('2026-10-26T11:00:00Z', 70)];
    const future = [p('2026-10-26T11:30:00Z', 66), p('2026-10-26T12:30:00Z', 60)];
    assert.deepEqual(guessLine({ past, future }), [past[1], ...future]);
  });
  it('skips a last point with no reading and drops a guess that is not after the join', () => {
    const past = [p('2026-10-26T10:00:00Z', 80), p('2026-10-26T11:00:00Z', null)];
    const future = [p('2026-10-26T09:00:00Z', 90), p('2026-10-26T11:30:00Z', 66)];
    assert.deepEqual(guessLine({ past, future }), [past[0], future[1]]);
  });
  it('is the guess alone when nothing was recorded', () => {
    const future = [p('2026-10-26T11:30:00Z', 66)];
    assert.deepEqual(guessLine({ past: [], future }), future);
  });
});

const w = (at: string, week_left: number | null) => ({ at, five_left: null, week_left });
const fresh = { five_hour: true, forecast: null, five_runs_out_at: null, week_runs_out_at: null, five_trace: [], week_trace: [] };
const by = {
  ...fresh,
  account: 'alpha',
  past: [w('2026-10-26T10:00:00Z', 60), w('2026-10-26T11:00:00Z', 55)],
  future: [w('2026-10-26T12:00:00Z', 50), w('2026-10-26T14:00:00Z', 40), w('2026-10-26T16:00:00Z', 30)],
  resets: [
    { at: '2026-10-25T00:00:00Z', window: '7d' as const, unused_pct: 18 },
    { at: '2026-10-25T05:00:00Z', window: '5h' as const },
    { at: '2026-10-26T15:00:00Z', window: '7d' as const },
  ],
};
const o = { now: '2026-10-26T11:00:00Z', by_account: [by] };

describe('weekResets', () => {
  it('lists the weekly resets of every account, oldest first, and none for a daemon without by_account', () => {
    assert.deepEqual(weekResets(o), [
      { account: 'alpha', at: '2026-10-25T00:00:00Z' },
      { account: 'alpha', at: '2026-10-26T15:00:00Z' },
    ]);
    assert.deepEqual(weekResets({}), []);
  });
});
describe('unusedAtResets', () => {
  const f = (at: string, unused_pct: number, unused_usd: number | null) => ({ at, unused_pct, unused_usd });
  const future = [
    p('2026-10-26T14:00:00Z', 40),
    p('2026-10-26T15:00:00Z', 100),
    p('2026-10-26T17:59:59Z', 30),
    p('2026-10-26T18:00:00Z', 90),
  ];
  const of = (...forecasts: (ReturnType<typeof f> | null)[]) => ({
    now: o.now,
    future,
    budget: { week_usd: 60 },
    by_account: forecasts.map((forecast, i) => ({ ...by, account: `a${i}`, forecast })),
  });
  it('marks each loss from 10% on the line just before its reset, sized by the shared budget, and sums them by the last reset', () => {
    const two = of(f('2026-10-26T18:00:00Z', 20, 6), f('2026-10-26T15:00:00Z', 50, 3));
    const r = unusedAtResets(two);
    assert.deepEqual(r.marks, [
      { account: 'a1', at: '2026-10-26T15:00:00Z', usd: 3, top: 40, height: 5 },
      { account: 'a0', at: '2026-10-26T18:00:00Z', usd: 6, top: 30, height: 10 },
    ]);
    assert.deepEqual(r.sum, { usd: 9, at: '2026-10-26T18:00:00Z', several: true });
  });
  it('marks nothing under 10%, with no dollars, at a passed reset, with no budget, or once the week ran out before it', () => {
    const quiet = of(f('2026-10-26T18:00:00Z', 9.9, 6), f('2026-10-26T18:00:00Z', 20, null), null);
    assert.deepEqual(unusedAtResets(quiet), { marks: [], sum: null });
    const passed = of(f('2026-10-26T10:00:00Z', 20, 6));
    assert.deepEqual(unusedAtResets(passed).marks, []);
    const loss = of(f('2026-10-26T18:00:00Z', 20, 6));
    assert.deepEqual(unusedAtResets({ ...loss, budget: undefined }).marks, []);
    assert.deepEqual(unusedAtResets({ ...loss, future: [p('2026-10-26T17:00:00Z', 0)] }).marks, []);
  });
});
describe('stopTime', () => {
  const now = Date.parse('2026-10-26T11:00:00Z');
  const at = (min: number) => new Date(now + min * 60_000).toISOString();
  const of = (min: number | null) => ({ by_account: [{ ...by, five_runs_out_at: min === null ? null : at(min) }] });
  it('is the time the daemon guesses, amber while it is 15 minutes or more away and under 95% used', () => {
    assert.deepEqual(stopTime({ o: of(112), account: 'alpha', usedPct: 62, now }), {
      at: at(112),
      leftMs: 112 * 60_000,
      left: '1h 52m',
      tone: 'warn',
    });
    assert.equal(stopTime({ o: of(15), account: 'alpha', usedPct: 94, now })?.tone, 'warn');
    assert.equal(stopTime({ o: of(15), account: 'alpha', usedPct: null, now })?.tone, 'warn');
  });
  it('is red under 15 minutes to go, or from 95% of the window used', () => {
    assert.equal(stopTime({ o: of(14), account: 'alpha', usedPct: 50, now })?.tone, 'bad');
    assert.equal(stopTime({ o: of(112), account: 'alpha', usedPct: 95, now })?.tone, 'bad');
  });
  it('is nothing when the daemon gives no time, the time has passed, the account is not listed, or the read is not in', () => {
    assert.equal(stopTime({ o: of(null), account: 'alpha', usedPct: 99, now }), null);
    assert.equal(stopTime({ o: of(0), account: 'alpha', usedPct: 100, now }), null);
    assert.equal(stopTime({ o: of(-5), account: 'alpha', usedPct: 100, now }), null);
    assert.equal(stopTime({ o: of(30), account: 'beta', usedPct: 50, now }), null);
    assert.equal(stopTime({ o: {}, account: 'alpha', usedPct: 50, now }), null);
    assert.equal(stopTime({ o: undefined, account: 'alpha', usedPct: 50, now }), null);
  });
  it('words the last minute as under a minute, never 0m, and says nothing at the stop or a second after it', () => {
    const secs = (s: number) => stopTime({ o: of(s / 60), account: 'alpha', usedPct: 50, now });
    assert.equal(secs(25 * 60)?.left, '25m');
    assert.equal(secs(60)?.left, '1m');
    assert.equal(secs(59)?.left, 'under a minute');
    assert.equal(secs(30)?.left, 'under a minute');
    assert.equal(secs(1)?.left, 'under a minute');
    assert.equal(secs(0), null);
    assert.equal(secs(-1), null);
  });
});
describe('axisTicks', () => {
  it('is a weekday per local midnight over days, and a clock every 6 hours over a day', () => {
    const t0 = new Date(2026, 9, 26, 10).getTime();
    const days = axisTicks(t0, t0 + 6 * 86_400_000);
    assert.equal(days.length, 6);
    assert.ok(days.every((t) => new Date(t.at).getHours() === 0));
    const hours = axisTicks(t0, t0 + 24 * 3_600_000);
    assert.deepEqual(
      hours.map((t) => new Date(t.at).getHours()),
      [12, 18, 0, 6],
    );
  });
  it('is empty for an empty span', () => assert.deepEqual(axisTicks(5, 5), []));
});

describe('costByAgent', () => {
  it('sums each agent over the days, agents in first-seen order', () => {
    const o = {
      cost_per_day: [
        { day: 'd1', agents: { a: 1, b: 2 } },
        { day: 'd2', agents: { a: 3 } },
      ],
    } as unknown as Outlook;
    assert.deepEqual(costByAgent(o), { agents: ['a', 'b'], sums: [4, 2], all: 6 });
    assert.equal(costByAgent({ cost_per_day: [] } as unknown as Outlook).all, 0);
  });
});

describe('when the week together runs out', () => {
  const now = '2026-01-01T00:00:00Z';
  it('is the first guessed point at 0% left after now, else none', () => {
    const future = [
      { at: now, left_pct: 0 },
      { at: '2026-01-02T00:00:00Z', left_pct: 10 },
      { at: '2026-01-03T00:00:00Z', left_pct: 0 },
    ];
    assert.equal(poolRunsOut({ now, future }), '2026-01-03T00:00:00Z');
    assert.equal(poolRunsOut({ now, future: future.slice(0, 2) }), null);
  });
  it('waits for the first weekly reset after it', () => {
    const by_account = [
      {
        account: 'a',
        resets: [
          { window: '7d', at: '2026-01-05T00:00:00Z' },
          { window: '5h', at: '2026-01-04T00:00:00Z' },
        ],
      },
    ];
    assert.equal(resetAfter({ by_account } as never, '2026-01-03T00:00:00Z'), '2026-01-05T00:00:00Z');
    assert.equal(resetAfter({ by_account } as never, '2026-01-06T00:00:00Z'), null);
  });
});

it('says the guessed loss alone, in money or percent, quiet under the line', () => {
  const f = { unused_usd: 3.28, unused_pct: 40 } as Parameters<typeof unusedAmount>[0];
  assert.equal(unusedAmount(f), '$3.28');
  assert.equal(unusedAmount({ ...f!, unused_usd: null }), '40%');
  assert.equal(unusedAmount({ ...f!, unused_pct: 1 }), null);
});
