import { describe, expect, it } from 'vitest';
import { personOf } from '#src/town/dress.ts';
import { faceSquare } from '#src/town/face.tsx';
import { HEADS, PEOPLE } from '#src/town/figures.gen.ts';

describe("an agent's person", () => {
  it('takes a look its own person, round again past the last', () => {
    expect(personOf(4)).toBe(PEOPLE[4]);
    expect(personOf(PEOPLE.length)).toBe(PEOPLE[0]);
    expect(personOf(-1)).toBe(PEOPLE[PEOPLE.length - 1]);
  });

  it("cuts a face from its own look's head: the whole head inside its square, the face down to the chin", () => {
    HEADS.forEach(([l, t, r, b], look) => {
      const [x, y, side] = faceSquare(look, { whole: true });
      expect([x <= l, y <= t, x + side >= r, y + side >= b]).toEqual([true, true, true, true]);
      const [, fy, face] = faceSquare(look, { whole: false });
      expect(fy + face).toBe(b);
    });
  });
});
