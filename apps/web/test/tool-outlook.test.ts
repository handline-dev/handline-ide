import assert from 'node:assert/strict';
import { describe, it } from 'vitest';
import type { Outlook } from '@handline/client';
import { placeWords } from '#src/usage/plotWords.ts';
import { byTool, partAtReading, toolOutlook, unusedWords } from '#src/usage/toolOutlook.ts';
import { levelAt } from '#src/usage/levelAt.ts';

const at = (h: number) => new Date(Date.UTC(2026, 9, 26, h)).toISOString();

describe('byTool', () => {
  it('lists Claude first, then Codex, then the rest, each in the order given', () => {
    const rows = [
      { n: 1, vendor: 'opencode' },
      { n: 2, vendor: 'codex' },
      { n: 3, vendor: 'claude' },
      { n: 4, vendor: 'codex' },
    ];
    assert.deepEqual(
      byTool(rows).map((g) => [g.vendor, g.accounts.map((a) => a.n)]),
      [
        ['claude', [3]],
        ['codex', [2, 4]],
        ['opencode', [1]],
      ],
    );
  });
});

describe('toolOutlook', () => {
  it("keeps only the tool's own account rows, and is null for a tool the daemon does not name", () => {
    const o = {
      now: at(0),
      by_vendor: [{ vendor: 'codex' }],
      by_account: [{ vendor: 'claude' }, { vendor: 'codex' }],
    } as unknown as Outlook;
    assert.deepEqual(toolOutlook(o, 'codex')?.by_account, [{ vendor: 'codex' }]);
    assert.equal(toolOutlook(o, 'claude'), null);
    assert.equal(toolOutlook(undefined, 'claude'), null);
  });
});

describe('partAtReading', () => {
  const p = (h: number, left: number) => ({ at: at(h), left });
  const HOUR = 3_600_000;
  const trace = [p(0, 100), p(2, 100), p(2, 90), p(5, 90), p(8, 90), p(8, 80), p(9, 80)];
  const t = { trace, readings: [p(0, 100), p(2, 90), p(8, 80)], read_at: at(8), now: at(9) };
  it('carries a level in grey between readings further apart than the gap, and parts the colour line there', () => {
    const r = partAtReading({ ...t, now: at(9) }, HOUR / 2);
    assert.deepEqual(r.unread, [
      { from: at(0), to: at(2), left: 100, read: at(0) },
      { from: at(2), to: at(8), left: 90, read: at(2) },
      { from: at(8), to: at(9), left: 80, read: at(8) },
    ]);
    assert.deepEqual(r.line, [p(0, 100), { at: at(2), left: null }, p(2, 100), p(2, 90), { at: at(8), left: null }, p(8, 90), p(8, 80)]);
  });
  it('never goes back in time where several stretches end between two trace points', () => {
    const sparse = [p(0, 100), p(5, 70), p(6, 60)];
    const readings = [p(0, 100), p(1, 95), p(2, 90), p(3, 80), p(4, 75), p(5, 70), p(6, 60)];
    const r = partAtReading({ trace: sparse, readings, read_at: at(6), now: at(7) }, HOUR / 2);
    const times = r.line.map((x) => Date.parse(x.at));
    assert.deepEqual(
      times,
      [...times].sort((a, b) => a - b),
    );
  });
  const thinned = [p(0, 90), p(8, 70)];
  it('runs the colour up to a grey stretch the thinned trace has no point at', () => {
    const readings = [p(0, 90), p(1, 90), p(2, 90), p(3, 90), p(4, 90), p(8, 70)];
    const r = partAtReading({ trace: thinned, readings, read_at: at(8), now: at(9) }, 1.5 * HOUR);
    assert.deepEqual(r.line, [p(0, 90), p(4, 90), { at: at(8), left: null }, p(8, 90), p(8, 70)]);
  });
  it('draws in colour a flat stretch read between two grey ones', () => {
    const readings = [p(0, 90), p(3, 90), p(4, 90), p(5, 90), p(8, 70)];
    const r = partAtReading({ trace: thinned, readings, read_at: at(8), now: at(9) }, 1.5 * HOUR);
    const parts = [p(0, 90), { at: at(3), left: null }, p(3, 90), p(5, 90), { at: at(8), left: null }, p(8, 90), p(8, 70)];
    assert.deepEqual(r.line, parts);
  });
  it('draws all in colour when readings come within the gap, and nothing grey with no reading time', () => {
    assert.deepEqual(partAtReading(t, 10 * HOUR), { line: trace, unread: [] });
    assert.deepEqual(partAtReading({ ...t, readings: [], read_at: null }, HOUR), { line: trace, unread: [] });
  });
});

describe('unusedWords', () => {
  const day = (iso: string) => iso.slice(11, 13);
  const claude = { name: 'Claude', usd: 5.54, at: at(4), several: false };
  it('says when for one tool, named or not, and names each of several', () => {
    assert.equal(unusedWords([claude], day), 'Claude $5.54 goes unused at reset 04');
    assert.equal(unusedWords([{ ...claude, name: '', several: true }], day), '$5.54 goes unused by 04');
    assert.equal(unusedWords([claude, { ...claude, name: 'Codex', usd: 3.1 }], day), 'Claude $5.54 · Codex $3.10 go unused');
    assert.equal(unusedWords([], day), null);
  });
});

describe('levelAt', () => {
  const points = [
    { at: at(0), left: 80 },
    { at: at(2), left: 60 },
    { at: at(4), left: null },
    { at: at(6), left: 40 },
  ];
  it('reads a point, or the line between two, and nothing outside them or across a gap', () => {
    assert.equal(levelAt(points, at(2)), 60);
    assert.equal(levelAt(points, at(1)), 70);
    assert.equal(levelAt(points, at(5)), null);
    assert.equal(levelAt(points, at(7)), null);
    assert.equal(levelAt(points.slice(1), at(1)), null);
  });
});

describe('placeWords', () => {
  const mark = (x: number, top = 100, bottom = 120) => ({ x, top, bottom, text: '$5.54 unused' });
  const place = (...marks: ReturnType<typeof mark>[]) => placeWords({ marks, now: 0, width: 400, height: 240 });
  it('goes right of its mark, and left of one near the right edge', () => {
    assert.deepEqual(place(mark(100)), [{ left: 108, top: 102 }]);
    const [edge] = place(mark(390));
    assert.ok(edge && edge.left < 390 - 80);
  });
  it('keeps two at one place apart, and off the other mark', () => {
    const [a, b] = place(mark(100), mark(112));
    assert.ok(a && b);
    assert.ok(a.left + 82 <= 109 || a.left >= 115 || a.top + 16 <= 100 || a.top >= 120);
    assert.ok(Math.abs(a.top - b.top) >= 16 || Math.abs(a.left - b.left) >= 81);
  });
  it('steps past a tall neighbour rather than away from its own height', () => {
    const [, low] = place(mark(380, 20, 240), mark(395, 215, 240));
    assert.ok(low && low.left + 88 < 380 && low.top > 200);
  });
  it('takes the other side when the now line is in the way, and none when neither side has room', () => {
    assert.deepEqual(placeWords({ marks: [mark(200)], now: 190, width: 400, height: 240 }), [{ left: 208, top: 102 }]);
    assert.deepEqual(
      placeWords({ marks: [mark(200)], now: 240, width: 400, height: 240 }).map((p) => p && p.left < 120),
      [true],
    );
    assert.deepEqual(placeWords({ marks: [mark(195)], now: 125, width: 250, height: 240 }), [null]);
  });
  it('leaves out words that would lie over others', () => {
    const [a, b] = placeWords({ marks: [mark(20, 0, 16), mark(24, 0, 16)], now: 0, width: 130, height: 16 });
    assert.ok(a && b === null);
  });
  it('has no place in a chart narrower than its words', () => {
    assert.deepEqual(placeWords({ marks: [mark(20)], now: 0, width: 40, height: 240 }), [null]);
  });
});
