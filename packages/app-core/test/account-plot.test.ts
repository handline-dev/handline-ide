import assert from 'node:assert/strict';
import { test } from 'node:test';
import { accountPlot, topLabels } from '#src/account-plot.ts';

const H = 3_600_000;
const NOW = Date.UTC(2026, 11, 8, 12);
const t = (h: number) => new Date(NOW + h * H).toISOString();
type Account = Parameters<typeof accountPlot>[0]['account'];

/** 40% left of the 5-hour window, going 20% an hour, its reset 3 hours on; a guess point each 1.75 hours as the daemon sends. */
const account = (over: Partial<Account> = {}): Account => ({
  account: 'a',
  past: [],
  future: Array.from({ length: 96 }, (_, i) => {
    const h = (i + 1) * 1.75;
    const five = h < 3 ? Math.max(0, 40 - 20 * h) : Math.max(0, 100 - 20 * ((h - 3) % 5));
    return { at: t(h), five_left: five, week_left: h < 100 ? 50 - h / 10 : 100 - (h - 100) / 10 };
  }),
  resets: [
    { at: t(-2), window: '5h' },
    { at: t(3), window: '5h' },
    { at: t(8), window: '5h' },
    { at: t(100), window: '7d' },
  ],
  five_hour: true,
  forecast: null,
  five_runs_out_at: t(2),
  week_runs_out_at: null,
  five_trace: [{ at: t(0), left: 40 }],
  week_trace: [{ at: t(0), left: 50 }],
  ...over,
});

test('a 5-hour chart ends with the window after the next reset, its guess a saw with its corners', () => {
  const p = accountPlot({ account: account(), window: '5h', now: t(0) })!;
  assert.deepEqual([p.from, p.to], [NOW - 24 * H, NOW + 8 * H]);
  const at = (h: number) => p.guess.filter((g) => g.at === t(h)).map((g) => Math.round(g.left));
  assert.deepEqual([at(0), at(2), at(3), at(8)], [[40], [0], [0, 100], [0]]);
  assert.deepEqual(p.named, [t(-2), t(3)]);
  assert.deepEqual(p.verdict, { kind: 'out', at: t(2) });
});

test('a week that lasts to its reset is on pace', () => {
  const p = accountPlot({ account: account(), window: '7d', now: t(0) })!;
  assert.deepEqual(p.verdict, { kind: 'pace' });
  assert.equal(p.guess.at(-1)!.at, t(168));
});

test('a week spent only later stays level until then, and falls once', () => {
  const left = (h: number) => (h < 50 ? 50 : h < 60 ? 50 - 5 * (h - 50) : h < 100 ? 0 : 100);
  const future = account().future.map((p, i) => ({ ...p, week_left: left((i + 1) * 1.75) }));
  const p = accountPlot({ account: account({ future, week_runs_out_at: t(60) }), window: '7d', now: t(0) })!;
  const before = p.guess.filter((g) => Date.parse(g.at) <= NOW + 50 * H);
  assert.ok(before.every((g) => g.left === 50));
  assert.deepEqual(
    p.guess.filter((g) => g.at === t(100)).map((g) => g.left),
    [0, 100],
  );
  assert.equal(p.guess.find((g) => g.left === 0)?.at, t(60));
  assert.deepEqual(p.verdict, { kind: 'out', at: t(60) });
});

test('no reading now: no guess and no verdict', () => {
  const week_trace = [
    { at: t(-9), left: 50 },
    { at: t(-7), left: null },
  ];
  const p = accountPlot({ account: account({ week_trace }), window: '7d', now: t(0) })!;
  assert.deepEqual([p.guess, p.verdict], [[], null]);
});

const fiveAhead = (left: (h: number) => number) => account().future.map((p, i) => ({ ...p, five_left: left((i + 1) * 1.75) }));

test('a reset that passed since the last reading: the guess goes on from the new window, not from the old level', () => {
  const plot = (pace: number) =>
    accountPlot({
      account: account({
        resets: [-1, 4, 9].map((h) => ({ at: t(h), window: '5h' as const })),
        five_trace: [{ at: t(0), left: 30 }],
        five_runs_out_at: null,
        future: fiveAhead((h) => 100 - pace * ((h + 1) % 5)),
      }),
      window: '5h',
      now: t(0),
    })!;
  const p = plot(15);
  assert.equal(Math.round(p.guess[0].left), 85);
  assert.ok(p.guess.every((g) => g.left > 0));
  assert.deepEqual(p.verdict, { kind: 'pace' });
  assert.ok(plot(0).guess.every((g) => g.left === 100));
});

test('with no 5-hour window open the guess starts again straight up in 5 hours', () => {
  const p = accountPlot({
    account: account({
      resets: [],
      five_trace: [{ at: t(0), left: 100 }],
      five_runs_out_at: null,
      future: fiveAhead((h) => 100 - 15 * (h % 5)),
    }),
    window: '5h',
    now: t(0),
  })!;
  assert.deepEqual(
    p.guess.filter((g) => g.at === t(5)).map((g) => Math.round(g.left)),
    [25, 100],
  );
});

test('no 5-hour limit has no 5-hour chart', () =>
  assert.equal(accountPlot({ account: account({ five_hour: false }), window: '5h', now: t(0) }), null));

test('of labels that would touch, now and the next reset stay and the past one goes', () => {
  const marks = [
    { at: t(-20), text: '16:00' },
    { at: t(-1), text: '11:00' },
    { at: t(1), text: '13:00' },
  ];
  const got = topLabels({ marks, now: NOW, from: NOW - 24 * H, to: NOW + 8 * H, width: 320 });
  assert.deepEqual(
    got.map((l) => l.text),
    ['now', '13:00', '16:00'],
  );
  assert.ok(got[1].x - got[0].x > 25, 'the next one is clear of now');
});
