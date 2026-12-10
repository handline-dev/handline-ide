import { describe, expect, it } from 'vitest';
import { coloursOf } from '#src/town/dress.ts';
import { faceSquare } from '#src/town/face.tsx';
import { BOTTOMS, HEADS, PEOPLE, TOPS } from '#src/town/figures.gen.ts';

describe("an agent's look", () => {
  it("wears its top's and bottom's colours and its head's skin, and the body's own in a colour not known here", () => {
    const [hood, specs] = [PEOPLE[1], PEOPLE[6]];
    expect(coloursOf({ head: 'hood', top: specs.top, bottom: specs.bottom })).toEqual([
      ...TOPS[specs.top],
      ...BOTTOMS[specs.bottom],
      ...hood.skin,
    ]);
    expect(coloursOf({ head: 'hood', top: 'none', bottom: 'none' })).toEqual(hood.skin);
  });

  it("cuts a face from its own look's head: the whole head inside its square, the face down to the chin", () => {
    HEADS.forEach(([l, t, r, b], i) => {
      const look = PEOPLE[i];
      const [x, y, side] = faceSquare(look, { whole: true });
      expect([x <= l, y <= t, x + side >= r, y + side >= b]).toEqual([true, true, true, true]);
      const [, fy, face] = faceSquare(look, { whole: false });
      expect(fy + face).toBe(b);
    });
  });
});
