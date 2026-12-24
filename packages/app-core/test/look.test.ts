import assert from 'node:assert/strict';
import { test } from 'node:test';
import { BOTTOMS, HEADS, KINDS, PEOPLE, SKINS, TOPS, WORN } from '#src/figures.gen.ts';
import { coloursOf, faceSquare, lookFrom, lookKey, OWN, ownColoursOf, skinOf, swapColours, underHat } from '#src/look.ts';

test("a look wears its top's and bottom's colours and its head's skin, and the body's own in a colour not known here", () => {
  const [hood, specs] = [PEOPLE[1], PEOPLE[6]];
  assert.deepEqual(coloursOf({ head: 'hood', top: specs.top, bottom: specs.bottom }), [
    ...TOPS[specs.top],
    ...BOTTOMS[specs.bottom],
    ...hood.features,
    ...hood.ownSkin,
  ]);
  assert.deepEqual(coloursOf({ head: 'hood', top: 'none', bottom: 'none' }), skinOf(hood));
});

test("a head takes any skin, with its own eyes on a light one and the skin's on a dark one, and its own skin for one not known here", () => {
  const [hood, EYES] = [PEOPLE[1], 0x3a251d];
  const eyes = (skin?: string) => new Map(skinOf({ ...hood, skin })).get(EYES);
  assert.equal(eyes('fair'), hood.features[0][1]);
  assert.equal(eyes('dark'), new Map(SKINS.dark).get(EYES));
  assert.deepEqual(skinOf({ ...hood, skin: 'none' }), skinOf(hood));
});

test('a look is read back from the word its setting keeps, with a kind of top, a skin, both or neither', () => {
  const look = { head: 'hood', top: 'sun', bottom: 'tan' };
  for (const l of [look, { ...look, kind: 'vest' }, { ...look, skin: 'tan' }, { ...look, kind: 'vest', skin: 'tan' }])
    assert.deepEqual(lookFrom(lookKey(l)), l);
  assert.deepEqual(
    KINDS.filter((k) => k in SKINS),
    [],
  );
});

test('a hat hides the hair above it, beside it too, in each cell by its own hat', () => {
  const picture = (rows: string[]) => Uint8ClampedArray.from(rows.flatMap((r) => [...r].flatMap((c) => [9, 9, 9, c === '#' ? 255 : 0])));
  const head = picture(['######', '######', '######']);
  underHat(head, picture(['......', '.#....', '..#...']), { width: 6, cell: 3 });
  assert.deepEqual(head, picture(['   ###', '## ###', '######']));
});

test("a face is cut from its own look's head: the whole head inside its square, the face down to the chin", () => {
  HEADS.forEach(([l, t, r, b], i) => {
    const look = PEOPLE[i];
    const [x, y, side] = faceSquare(look, { whole: true });
    assert.deepEqual([x <= l, y <= t, x + side >= r, y + side >= b], [true, true, true, true]);
    const [, fy, face] = faceSquare(look, { whole: false });
    assert.equal(fy + face, b);
    for (const [kind, worn] of Object.entries(WORN)) {
      const [wx, wy, wide] = faceSquare({ ...look, kind }, { whole: true });
      assert.deepEqual([wx <= worn.box[0], wy <= worn.box[1], wx + wide >= worn.box[2], wy + wide >= b], [true, true, true, true]);
    }
  });
});

test('colours are swapped in the pixels that have them, never in a clear one, and its alpha is left', () => {
  const px = Uint8ClampedArray.from([1, 2, 3, 255, 1, 2, 3, 0, 9, 9, 9, 128]);
  swapColours(px, [[0x010203, 0xaabbcc]]);
  assert.deepEqual([...px], [0xaa, 0xbb, 0xcc, 255, 1, 2, 3, 0, 9, 9, 9, 128]);
});

test('a colour a browser nudged a step or two is swapped as the colour it was, one further off is left', () => {
  const px = Uint8ClampedArray.from([0x56, 0x8e, 0xa3, 255, 0x59, 0x8d, 0xa4, 255, 0x5c, 0x8d, 0xa4, 255]);
  swapColours(px, [[0x568da4, 0xaabbcc]]);
  assert.deepEqual([...px], [0xaa, 0xbb, 0xcc, 255, 0xaa, 0xbb, 0xcc, 255, 0x5c, 0x8d, 0xa4, 255]);
});

test("the founder's own figure keeps the clothes it is drawn in, and changes only the one picked", () => {
  assert.deepEqual(ownColoursOf(OWN), { jacket: [], trousers: [] });
  const { jacket, trousers } = ownColoursOf({ ...OWN, top: 'green' });
  assert.ok(jacket.length > 0);
  assert.deepEqual(trousers, []);
});
