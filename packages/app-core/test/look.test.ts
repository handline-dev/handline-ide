import assert from 'node:assert/strict';
import { test } from 'node:test';
import { BOTTOMS, HEADS, PEOPLE, TOPS } from '#src/figures.gen.ts';
import { coloursOf, faceSquare, OWN, ownColoursOf, swapColours } from '#src/look.ts';

test("a look wears its top's and bottom's colours and its head's skin, and the body's own in a colour not known here", () => {
  const [hood, specs] = [PEOPLE[1], PEOPLE[6]];
  assert.deepEqual(coloursOf({ head: 'hood', top: specs.top, bottom: specs.bottom }), [
    ...TOPS[specs.top],
    ...BOTTOMS[specs.bottom],
    ...hood.skin,
  ]);
  assert.deepEqual(coloursOf({ head: 'hood', top: 'none', bottom: 'none' }), hood.skin);
});

test("a face is cut from its own look's head: the whole head inside its square, the face down to the chin", () => {
  HEADS.forEach(([l, t, r, b], i) => {
    const look = PEOPLE[i];
    const [x, y, side] = faceSquare(look, { whole: true });
    assert.deepEqual([x <= l, y <= t, x + side >= r, y + side >= b], [true, true, true, true]);
    const [, fy, face] = faceSquare(look, { whole: false });
    assert.equal(fy + face, b);
  });
});

test('colours are swapped in the pixels that have them, never in a clear one, and its alpha is left', () => {
  const px = Uint8ClampedArray.from([1, 2, 3, 255, 1, 2, 3, 0, 9, 9, 9, 128]);
  swapColours(px, [[0x010203, 0xaabbcc]]);
  assert.deepEqual([...px], [0xaa, 0xbb, 0xcc, 255, 1, 2, 3, 0, 9, 9, 9, 128]);
});

test("the founder's own figure keeps the clothes it is drawn in, and changes only the one picked", () => {
  assert.deepEqual(ownColoursOf(OWN), { jacket: [], trousers: [] });
  const { jacket, trousers } = ownColoursOf({ ...OWN, top: 'green' });
  assert.ok(jacket.length > 0);
  assert.deepEqual(trousers, []);
});
