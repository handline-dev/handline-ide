// Made by tools/sprites/people.py from the people's layers: never edit by hand.
/** What colours of the shared body become, as [the body's, theirs], 0xRRGGBB. */
export type Swaps = readonly (readonly [number, number])[];
/** The people, in look order: their head's sheet (public/town/agents/heads/<head>.png), the colours of their own sweater (of
 *  TOPS) and trousers (of BOTTOMS), and what the skin of the body's hands becomes on them. */
export const PEOPLE: readonly { head: string; top: string; bottom: string; skin: Swaps }[] = [
  { head: 'beanie', top: 'green', bottom: 'charcoal', skin: [[0xfdd2a1, 0xfdd2a3], [0xd59961, 0xd59962]] },
  { head: 'hood', top: 'teal', bottom: 'navy', skin: [[0xfdd2a1, 0x9d644b], [0xd59961, 0x84492d]] },
  { head: 'afro', top: 'yellow', bottom: 'charcoal', skin: [[0xfdd2a1, 0xba7c4e], [0xd59961, 0x9d5a2f]] },
  { head: 'bob', top: 'cream', bottom: 'steel', skin: [[0xfdd2a1, 0xffeee6], [0xd59961, 0xd7ad8b]] },
  { head: 'cap', top: 'orange', bottom: 'charcoal', skin: [[0xfdd2a1, 0xfdd2a3], [0xd59961, 0xd59962]] },
  { head: 'pony', top: 'amber', bottom: 'denim', skin: [[0xfdd2a1, 0xfdd1a3], [0xd59961, 0xd59862]] },
  { head: 'specs', top: 'wine', bottom: 'khaki', skin: [[0xfdd2a1, 0x795035], [0xd59961, 0x663a20]] },
  { head: 'ginger', top: 'sky', bottom: 'charcoal', skin: [[0xfdd2a1, 0xfed2a3], [0xd59961, 0xd69962]] },
  { head: 'buzz', top: 'sage', bottom: 'tan', skin: [[0xfdd2a1, 0xa55e35], [0xd59961, 0x8b4420]] },
  { head: 'hijab', top: 'navy', bottom: 'grey', skin: [[0xfdd2a1, 0xfdd2a3], [0xd59961, 0xd59962]] },
  { head: 'bun', top: 'blue', bottom: 'charcoal', skin: [[0xfdd2a1, 0xfdd1a3], [0xd59961, 0xd59862]] },
  { head: 'silver', top: 'purple', bottom: 'charcoal', skin: [[0xfdd2a1, 0xfed2a3], [0xd59961, 0xd69962]] },
  { head: 'locs', top: 'graphite', bottom: 'olive', skin: [[0xfdd2a1, 0x8a4c2c], [0xd59961, 0x74371b]] },
  { head: 'bucket', top: 'red', bottom: 'charcoal', skin: [[0xfdd2a1, 0x8b523a], [0xd59961, 0x753c23]] },
  { head: 'flatcap', top: 'brown', bottom: 'brown', skin: [[0xfdd2a1, 0xfdd2a3], [0xd59961, 0xd59962]] },
  { head: 'long', top: 'lilac', bottom: 'charcoal', skin: [[0xfdd2a1, 0xfed2a3], [0xd59961, 0xd69962]] },
  { head: 'braids', top: 'olive', bottom: 'charcoal', skin: [[0xfdd2a1, 0xfdd2a3], [0xd59961, 0xd59962]] },
  { head: 'glasses', top: 'slate', bottom: 'charcoal', skin: [[0xfdd2a1, 0xfed2a3], [0xd59961, 0xd69962]] },
];
/** The colours a sweater can be, by name. */
export const TOPS: Record<string, Swaps> = {
  green: [[0x568da4, 0x5c9250], [0x3f6b83, 0x466f3d], [0x2b4d62, 0x324f2c], [0x1f3440, 0x22361e]],
  teal: [[0x568da4, 0x2a8498], [0x3f6b83, 0x206473], [0x2b4d62, 0x174853], [0x1f3440, 0x103138]],
  yellow: [[0x568da4, 0xe8be58], [0x3f6b83, 0xb09043], [0x2b4d62, 0x7e6730], [0x1f3440, 0x564621]],
  cream: [[0x568da4, 0xece4d6], [0x3f6b83, 0xb3ada2], [0x2b4d62, 0x807c74], [0x1f3440, 0x57544f]],
  orange: [[0x568da4, 0xe4743e], [0x3f6b83, 0xad582f], [0x2b4d62, 0x7c3f22], [0x1f3440, 0x542b17]],
  amber: [[0x568da4, 0xe8ac3a], [0x3f6b83, 0xb0832c], [0x2b4d62, 0x7e5e20], [0x1f3440, 0x564015]],
  wine: [[0x568da4, 0x962a48], [0x3f6b83, 0x722037], [0x2b4d62, 0x521727], [0x1f3440, 0x38101b]],
  sky: [[0x568da4, 0x75aed1], [0x3f6b83, 0x59849f], [0x2b4d62, 0x405f72], [0x1f3440, 0x2b404d]],
  sage: [[0x568da4, 0x77a772], [0x3f6b83, 0x5a7f57], [0x2b4d62, 0x415b3e], [0x1f3440, 0x2c3e2a]],
  navy: [[0x568da4, 0x34487a], [0x3f6b83, 0x27375d], [0x2b4d62, 0x1c2742], [0x1f3440, 0x131b2d]],
  blue: [[0x568da4, 0x466496], [0x3f6b83, 0x354c72], [0x2b4d62, 0x263652], [0x1f3440, 0x1a2538]],
  purple: [[0x568da4, 0x955ad2], [0x3f6b83, 0x71449f], [0x2b4d62, 0x513172], [0x1f3440, 0x37214e]],
  graphite: [[0x568da4, 0x5c5c60], [0x3f6b83, 0x464649], [0x2b4d62, 0x323234], [0x1f3440, 0x222224]],
  red: [[0x568da4, 0xce5448], [0x3f6b83, 0x9c4037], [0x2b4d62, 0x702e27], [0x1f3440, 0x4c1f1b]],
  brown: [[0x568da4, 0x8c684a], [0x3f6b83, 0x6a4f38], [0x2b4d62, 0x4c3928], [0x1f3440, 0x34261b]],
  lilac: [[0x568da4, 0xb096ce], [0x3f6b83, 0x86729c], [0x2b4d62, 0x605270], [0x1f3440, 0x41384c]],
  olive: [[0x568da4, 0x708440], [0x3f6b83, 0x556431], [0x2b4d62, 0x3d4823], [0x1f3440, 0x293118]],
  slate: [[0x568da4, 0x606c82], [0x3f6b83, 0x495263], [0x2b4d62, 0x343b47], [0x1f3440, 0x242830]],
};
/** The colours trousers can be, by name. */
export const BOTTOMS: Record<string, Swaps> = {
  charcoal: [],
  navy: [[0x484848, 0x284058], [0x363636, 0x1e3042], [0x222223, 0x131e2a]],
  steel: [[0x484848, 0x70797c], [0x363636, 0x545b5d], [0x222223, 0x35393b]],
  denim: [[0x484848, 0x345070], [0x363636, 0x273c54], [0x222223, 0x192635]],
  khaki: [[0x484848, 0xb0a06c], [0x363636, 0x847851], [0x222223, 0x534c33]],
  tan: [[0x484848, 0xa88e6e], [0x363636, 0x7e6a52], [0x222223, 0x504334]],
  grey: [[0x484848, 0x8c8c8c], [0x363636, 0x696969], [0x222223, 0x424242]],
  olive: [[0x484848, 0x545a3a], [0x363636, 0x3f442c], [0x222223, 0x282b1b]],
  brown: [[0x484848, 0x585048], [0x363636, 0x423c36], [0x222223, 0x2a2622]],
};
/** The kinds of top a body can wear besides the sweater, each its own sheets (public/town/agents/body/<kind>/). */
export const KINDS: readonly string[] = ['hoodie', 'shirt', 'jacket', 'tee'];
/** Each agents' sheet, by name: whether it faces right (its heads mirrored), and per frame the head drawn (0 toward us, 1 away,
 *  2 to the left), the cell row its top goes on, and how many rows from the cell's top the body draws over it again. */
export const POSES: Record<string, { right: boolean; frames: readonly (readonly [number, number, number])[] }> = {
  'walk-front': { right: false, frames: [[0, 1, 0], [0, 1, 0], [0, 1, 0], [0, 1, 0]] },
  'walk-back': { right: false, frames: [[1, 1, 0], [1, 1, 0], [1, 1, 0], [1, 0, 0]] },
  'walk-side': { right: true, frames: [[2, 0, 0], [2, 5, 0], [2, 0, 0], [2, 5, 0]] },
  'type-front': { right: false, frames: [[0, 5, 0]] },
  'type-back': { right: false, frames: [[1, 3, 0]] },
  'sit-front': { right: false, frames: [[0, 5, 0]] },
  'sit-back': { right: false, frames: [[1, 3, 0]] },
  'sip-front': { right: false, frames: [[0, 5, 0], [0, 0, 44], [0, 0, 44], [0, 0, 44]] },
  'chair-front': { right: false, frames: [[0, 0, 0], [0, 0, 44], [0, 0, 44], [0, 0, 44]] },
  'sofa-front': { right: false, frames: [[0, 5, 0]] },
  'sofa-side': { right: true, frames: [[2, 3, 0]] },
};
/** Each agents' sheet, by name: for each person, its first frame's figure as [top row, first column, column past the last], in
 *  sheet pixels. */
export const FIGURES: Record<string, readonly (readonly [number, number, number])[]> = {
  'walk-front': [[18, 10, 40], [18, 9, 40], [16, 9, 40], [18, 10, 40], [18, 10, 40], [18, 10, 40], [18, 10, 40], [17, 9, 40], [18, 10, 40], [18, 10, 40], [13, 10, 40], [18, 8, 40], [17, 10, 40], [17, 9, 40], [18, 10, 40], [18, 10, 40], [18, 10, 40], [18, 10, 40]],
  'walk-back': [[18, 10, 39], [18, 8, 39], [16, 8, 40], [18, 10, 39], [18, 10, 39], [18, 10, 39], [18, 10, 39], [17, 9, 39], [18, 10, 39], [18, 10, 39], [13, 10, 39], [18, 10, 39], [17, 10, 39], [17, 9, 39], [18, 10, 40], [18, 10, 39], [18, 10, 39], [18, 10, 39]],
  'walk-side': [[17, 13, 39], [17, 13, 39], [15, 12, 41], [17, 13, 40], [17, 11, 39], [17, 11, 40], [17, 13, 39], [16, 12, 41], [17, 13, 39], [17, 13, 39], [13, 11, 40], [17, 13, 40], [16, 12, 39], [16, 12, 41], [17, 13, 42], [17, 13, 40], [17, 13, 40], [17, 13, 40]],
  'type-front': [[22, 10, 40], [22, 9, 40], [20, 9, 40], [22, 10, 40], [22, 10, 40], [22, 10, 40], [22, 10, 40], [21, 9, 40], [22, 10, 40], [22, 10, 40], [17, 10, 40], [22, 8, 40], [21, 10, 40], [21, 9, 40], [22, 10, 40], [22, 10, 40], [22, 10, 40], [22, 10, 40]],
  'type-back': [[20, 6, 42], [20, 6, 42], [18, 6, 42], [20, 6, 42], [20, 6, 42], [20, 6, 42], [20, 6, 42], [19, 6, 42], [20, 6, 42], [20, 6, 42], [15, 6, 42], [20, 6, 42], [19, 6, 42], [19, 6, 42], [20, 6, 42], [20, 6, 42], [20, 6, 42], [20, 6, 42]],
  'sit-front': [[22, 10, 40], [22, 9, 40], [20, 9, 40], [22, 10, 40], [22, 10, 40], [22, 10, 40], [22, 10, 40], [21, 9, 40], [22, 10, 40], [22, 10, 40], [17, 10, 40], [22, 8, 40], [21, 10, 40], [21, 9, 40], [22, 10, 40], [22, 10, 40], [22, 10, 40], [22, 10, 40]],
  'sit-back': [[20, 8, 40], [20, 8, 40], [18, 8, 40], [20, 8, 40], [20, 8, 40], [20, 8, 40], [20, 8, 40], [19, 8, 40], [20, 8, 40], [20, 8, 40], [15, 8, 40], [20, 8, 40], [19, 8, 40], [19, 8, 40], [20, 8, 40], [20, 8, 40], [20, 8, 40], [20, 8, 40]],
  'sip-front': [[22, 10, 40], [22, 9, 40], [20, 9, 40], [22, 10, 40], [22, 10, 40], [22, 10, 40], [22, 10, 40], [21, 9, 40], [22, 10, 40], [22, 10, 40], [17, 10, 40], [22, 8, 40], [21, 10, 40], [21, 9, 40], [22, 10, 40], [22, 10, 40], [22, 10, 40], [22, 10, 40]],
  'chair-front': [[17, 10, 40], [17, 9, 40], [15, 9, 40], [17, 10, 40], [17, 10, 40], [17, 10, 40], [17, 10, 40], [16, 9, 40], [17, 10, 40], [17, 10, 40], [12, 10, 40], [17, 8, 40], [16, 10, 40], [16, 9, 40], [17, 10, 40], [17, 10, 40], [17, 10, 40], [17, 10, 40]],
  'sofa-front': [[22, 10, 40], [22, 9, 40], [20, 9, 40], [22, 10, 40], [22, 10, 40], [22, 10, 40], [22, 10, 40], [21, 9, 40], [22, 10, 40], [22, 10, 40], [17, 10, 40], [22, 8, 40], [21, 10, 40], [21, 9, 40], [22, 10, 40], [22, 10, 40], [22, 10, 40], [22, 10, 40]],
  'sofa-side': [[20, 13, 46], [20, 13, 46], [18, 12, 46], [20, 13, 46], [20, 11, 46], [20, 11, 46], [20, 13, 46], [19, 12, 46], [20, 13, 46], [20, 13, 46], [16, 11, 46], [20, 13, 46], [19, 12, 46], [19, 12, 46], [20, 13, 46], [20, 13, 46], [20, 13, 46], [20, 13, 46]],
};
/** Each person's head alone, toward the viewer in walk-front's first frame, as [left, top, right, bottom] (right and bottom past
 *  its last), in sheet pixels. */
export const HEADS: readonly (readonly [number, number, number, number])[] = [[10, 18, 38, 47], [9, 18, 40, 52], [9, 16, 40, 45], [10, 18, 38, 46], [10, 18, 38, 45], [10, 18, 38, 45], [10, 18, 38, 45], [9, 17, 39, 45], [10, 18, 38, 45], [11, 18, 37, 54], [10, 13, 38, 45], [8, 18, 39, 45], [10, 17, 38, 45], [9, 17, 40, 45], [10, 18, 38, 46], [10, 18, 38, 50], [10, 18, 38, 55], [10, 18, 38, 45]];
