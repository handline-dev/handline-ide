import { describe, expect, it } from 'vitest';
import { litOf, SPOT_PAD } from '#src/town/lit.ts';
import { figureSpan, type Box, type Cast } from '#src/town/people.ts';
import { PEOPLE } from '@handline/app-core/look';
import type { Person } from '#src/town/model.ts';
import { STANDING } from '#src/town/poses.ts';

const person = (key: string) => ({ key, name: key, activity: 'resting', doing: null, queue: 0, cached: false }) as Person;
const cell = (cx: number, top: number): Box => ({ x: cx - 15, y: top, w: 30, h: 50 });
const empty = (): Cast => ({ figures: [], heads: [], bubbles: [], spots: [], others: [], desks: [], papers: [], names: [], shadows: [] });
/** One drawn at `cx` with its head top at `head` in a cell from `top`; its name under it at `name`, or over it with `up`. */
function add(
  cast: Cast,
  key: string,
  { cx, top, head, name, up = false }: { cx: number; top: number; head: number; name: number; up?: boolean },
) {
  const p = person(key);
  cast.figures.push({ person: p, look: PEOPLE[0], pose: STANDING, box: cell(cx, top), x: 0, z: 0, rule: { a: 0, b: 0 } });
  cast.heads.push({ key, x: cx, y: head });
  cast.names.push({ person: p, x: cx, y: name, up });
  return p;
}

describe('litOf', () => {
  it('lights one standing from the top of its head to its name, and its bubble', () => {
    const cast = empty();
    const p = add(cast, 'a', { cx: 100, top: 40, head: 50, name: 92 });
    cast.spots.push({ ...cell(100, 40), person: p, at: [1, 1] });
    cast.bubbles.push({ key: 'a', x: 110, y: 44, w: 19, h: 19 });
    const { box } = litOf(cast, 'a')!;
    const span = figureSpan({ box: cell(100, 40), pose: STANDING, look: PEOPLE[0] });
    expect(box).toEqual({ x: span.x, y: 44, w: 129 - span.x, h: 92 + 10 - 44 });
  });

  it('lights the Your turn hand of one that asks, beside its head, or over it while it stands in line', () => {
    const cast = empty();
    const p = add(cast, 'a', { cx: 100, top: 40, head: 50, name: 92 });
    cast.spots.push({ ...cell(100, 40), person: p, at: [1, 1] });
    p.activity = 'you';
    // The hand's middle is 11 right of the head's top middle and 2 down: it reaches to x 118 and y 45.
    const { box } = litOf(cast, 'a')!;
    expect(box.y).toBeCloseTo(45);
    expect(box.x + box.w).toBeCloseTo(118);
    p.visit = { tag: 'a' };
    expect(litOf(cast, 'a')!.box.y).toBeCloseTo(50 - 1.5 - 2 * 7);
  });

  it('lights its own end of the desk, not the one sitting across or beside', () => {
    const cast = empty();
    // Facing us over a desk from y 80 to 120, its name over it; another sits across with its head at 100, a third beside at x 140.
    const p = add(cast, 'a', { cx: 100, top: 40, head: 50, name: 45, up: true });
    cast.desks.push({ x: 70, y: 80, w: 100, h: 40, person: p, at: [1, 1] });
    add(cast, 'across', { cx: 100, top: 95, head: 100, name: 150 });
    add(cast, 'beside', { cx: 140, top: 40, head: 50, name: 45, up: true });
    const { box } = litOf(cast, 'a')!;
    const span = figureSpan({ box: cell(100, 40), pose: STANDING, look: PEOPLE[0] });
    expect([box.x, box.x + box.w]).toEqual([span.x, span.x + span.w]);
    expect([box.y, box.y + box.h]).toEqual([35, 100 - SPOT_PAD - 2]);
    // However close the one across, its own head stays lit.
    cast.heads.find((h) => h.key === 'across')!.y = 81;
    expect(litOf(cast, 'a')!.box.h).toBeGreaterThan(0);
  });
});
