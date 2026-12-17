// Made by tools/sprites/people.py from the people's layers: never edit by hand.
/** What colours of the shared body become, as [the body's, theirs], 0xRRGGBB. */
export type Swaps = readonly (readonly [number, number])[];
/** The people, in look order: their head's sheet (public/town/agents/heads/<head>.png), the colours of their own sweater (of
 *  TOPS) and trousers (of BOTTOMS), and what the key colours of a head and of the body's hands become on them: their `features`
 *  (eyes, brows and mouth lines) in any skin that does not darken them itself, and their `ownSkin`. */
export const PEOPLE: readonly { head: string; top: string; bottom: string; features: Swaps; ownSkin: Swaps }[] = [
  { head: 'beanie', top: 'green', bottom: 'charcoal', features: [[0x3a251d, 0x3b241b], [0x5f3c2d, 0x5d3b2c], [0x79472f, 0x8b523a]], ownSkin: [[0xfdd2a1, 0xfdd2a3], [0xd59961, 0xd59962], [0x9d644b, 0x9d644c]] },
  { head: 'hood', top: 'teal', bottom: 'navy', features: [[0x3a251d, 0x3b241b]], ownSkin: [[0xfdd2a1, 0x9d644b], [0xd59961, 0x84492d], [0x9d644b, 0x452219], [0x3a251d, 0x1a100e], [0x5f3c2d, 0x1a100e], [0x79472f, 0x1a100e]] },
  { head: 'afro', top: 'yellow', bottom: 'charcoal', features: [[0x3a251d, 0x452725], [0x5f3c2d, 0x7b3522]], ownSkin: [[0xfdd2a1, 0xba7c4e], [0xd59961, 0x9d5a2f], [0x9d644b, 0x733b24]] },
  { head: 'bob', top: 'cream', bottom: 'steel', features: [[0x3a251d, 0x563829], [0x5f3c2d, 0x80402c]], ownSkin: [[0xfdd2a1, 0xffeee6], [0xd59961, 0xd7ad8b], [0x9d644b, 0x9e716b]] },
  { head: 'cap', top: 'orange', bottom: 'charcoal', features: [[0x3a251d, 0x3b241b], [0x5f3c2d, 0x5d3b2c], [0x79472f, 0x8b523a]], ownSkin: [[0xfdd2a1, 0xfdd2a3], [0xd59961, 0xd59962], [0x9d644b, 0x9d644c]] },
  { head: 'pony', top: 'amber', bottom: 'denim', features: [[0x3a251d, 0x341f1b], [0x5f3c2d, 0x493227], [0x79472f, 0x783a28]], ownSkin: [[0xfdd2a1, 0xfdd1a3], [0xd59961, 0xd59862], [0x9d644b, 0x9d644c]] },
  { head: 'specs', top: 'wine', bottom: 'khaki', features: [[0x3a251d, 0x452725]], ownSkin: [[0xfdd2a1, 0x795035], [0xd59961, 0x663a20], [0x9d644b, 0x361b12], [0x3a251d, 0x1a100e], [0x5f3c2d, 0x1a100e], [0x79472f, 0x1a100e]] },
  { head: 'ginger', top: 'sky', bottom: 'charcoal', features: [[0x3a251d, 0x3f271c], [0x5f3c2d, 0x77472e]], ownSkin: [[0xfdd2a1, 0xfed2a3], [0xd59961, 0xd69962], [0x9d644b, 0x9e644c]] },
  { head: 'buzz', top: 'sage', bottom: 'tan', features: [[0x3a251d, 0x3f271c]], ownSkin: [[0xfdd2a1, 0xa55e35], [0xd59961, 0x8b4420], [0x9d644b, 0x492012], [0x3a251d, 0x1a100e], [0x5f3c2d, 0x1a100e], [0x79472f, 0x1a100e]] },
  { head: 'hijab', top: 'navy', bottom: 'grey', features: [[0x3a251d, 0x3b241b], [0x5f3c2d, 0x5d3b2c], [0x79472f, 0x8b523a]], ownSkin: [[0xfdd2a1, 0xfdd2a3], [0xd59961, 0xd59962], [0x9d644b, 0x9d644c]] },
  { head: 'bun', top: 'blue', bottom: 'charcoal', features: [[0x3a251d, 0x40261b], [0x5f3c2d, 0x503628], [0x79472f, 0x7c3d2a]], ownSkin: [[0xfdd2a1, 0xfdd1a3], [0xd59961, 0xd59862], [0x9d644b, 0x9d644c]] },
  { head: 'silver', top: 'purple', bottom: 'charcoal', features: [[0x3a251d, 0x3f271c], [0x5f3c2d, 0x77472e]], ownSkin: [[0xfdd2a1, 0xfed2a3], [0xd59961, 0xd69962], [0x9d644b, 0x9e644c]] },
  { head: 'locs', top: 'graphite', bottom: 'olive', features: [[0x3a251d, 0x20130e], [0x5f3c2d, 0x2a1a12]], ownSkin: [[0xfdd2a1, 0x8a4c2c], [0xd59961, 0x74371b], [0x9d644b, 0x3d190e], [0x3a251d, 0x1a100e], [0x5f3c2d, 0x1a100e], [0x79472f, 0x1a100e]] },
  { head: 'bucket', top: 'red', bottom: 'charcoal', features: [[0x3a251d, 0x3b241b]], ownSkin: [[0xfdd2a1, 0x8b523a], [0xd59961, 0x753c23], [0x9d644b, 0x3d1c13], [0x3a251d, 0x1a100e], [0x5f3c2d, 0x1a100e], [0x79472f, 0x1a100e]] },
  { head: 'flatcap', top: 'brown', bottom: 'brown', features: [[0x3a251d, 0x5d3b2c], [0x5f3c2d, 0x8b523a]], ownSkin: [[0xfdd2a1, 0xfdd2a3], [0xd59961, 0xd59962], [0x9d644b, 0x9d644c]] },
  { head: 'long', top: 'lilac', bottom: 'charcoal', features: [[0x3a251d, 0x4a2e22], [0x5f3c2d, 0x7a3c2b]], ownSkin: [[0xfdd2a1, 0xfed2a3], [0xd59961, 0xd69962], [0x9d644b, 0x9e644c]] },
  { head: 'braids', top: 'olive', bottom: 'charcoal', features: [[0x3a251d, 0x1e0c07], [0x5f3c2d, 0x4a3225], [0x79472f, 0x773c29]], ownSkin: [[0xfdd2a1, 0xfdd2a3], [0xd59961, 0xd59962], [0x9d644b, 0x9d644c]] },
  { head: 'glasses', top: 'slate', bottom: 'charcoal', features: [[0x3a251d, 0x5c3e2d], [0x5f3c2d, 0x77472e]], ownSkin: [[0xfdd2a1, 0xfed2a3], [0xd59961, 0xd69962], [0x9d644b, 0x9e644c]] },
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
  sun: [[0x568da4, 0xfecf00], [0x3f6b83, 0xc19d00], [0x2b4d62, 0x8a7100], [0x1f3440, 0x5e4d00]],
  charcoal: [[0x568da4, 0x484848], [0x3f6b83, 0x373737], [0x2b4d62, 0x272727], [0x1f3440, 0x1b1b1b]],
  sand: [[0x568da4, 0xd5c289], [0x3f6b83, 0xa29368], [0x2b4d62, 0x746a4b], [0x1f3440, 0x4f4833]],
  forest: [[0x568da4, 0x20492c], [0x3f6b83, 0x183721], [0x2b4d62, 0x112818], [0x1f3440, 0x0c1b10]],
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
/** The skins a face and hands can have besides the person's own, by name. */
export const SKINS: Record<string, Swaps> = {
  fair: [[0xfdd2a1, 0xffe6d6], [0xd59961, 0xd7a881], [0x9d644b, 0x9e6e64]],
  light: [[0xfdd2a1, 0xfdd2a3], [0xd59961, 0xd59962], [0x9d644b, 0x9d644c]],
  tan: [[0xfdd2a1, 0xdea470], [0xd59961, 0xbb7743], [0x9d644b, 0x8a4e34]],
  brown: [[0xfdd2a1, 0xba7c4e], [0xd59961, 0x9d5a2f], [0x9d644b, 0x733b24]],
  deep: [[0xfdd2a1, 0x9d5e3e], [0xd59961, 0x844425], [0x9d644b, 0x452014], [0x3a251d, 0x1a100e], [0x5f3c2d, 0x1a100e], [0x79472f, 0x1a100e]],
  dark: [[0xfdd2a1, 0x795035], [0xd59961, 0x663a20], [0x9d644b, 0x361b12], [0x3a251d, 0x1a100e], [0x5f3c2d, 0x1a100e], [0x79472f, 0x1a100e]],
};
/** The kinds of top a body can wear besides the sweater, each its own sheets (public/town/agents/body/<kind>/). */
export const KINDS: readonly string[] = ['hoodie', 'shirt', 'jacket', 'tee', 'headphones', 'blazer', 'tie', 'polo', 'waistcoat', 'trench', 'quill', 'satchel', 'camera', 'megaphone', 'apron', 'labcoat', 'vest', 'hivis'];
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
  'carry-front': { right: false, frames: [[0, 1, 0], [0, 1, 0], [0, 1, 0], [0, 1, 0]] },
  'carry-side': { right: true, frames: [[2, 0, 0], [2, 5, 0], [2, 0, 0], [2, 5, 0]] },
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
  'carry-front': [[18, 10, 40], [18, 9, 40], [16, 9, 40], [18, 10, 40], [18, 10, 40], [18, 10, 40], [18, 10, 40], [17, 9, 40], [18, 10, 40], [18, 10, 40], [13, 10, 40], [18, 8, 40], [17, 10, 40], [17, 9, 40], [18, 10, 40], [18, 10, 40], [18, 10, 40], [18, 10, 40]],
  'carry-side': [[17, 13, 39], [17, 13, 39], [15, 12, 41], [17, 13, 40], [17, 11, 39], [17, 11, 40], [17, 13, 39], [16, 12, 41], [17, 13, 39], [17, 13, 39], [13, 11, 40], [17, 13, 40], [16, 12, 39], [16, 12, 41], [17, 13, 42], [17, 13, 40], [17, 13, 40], [17, 13, 40]],
};
/** The same for each kind of top alone, with what it carries and wears on the head. */
export const KIND_FIGURES: Record<string, Readonly<Record<string, readonly [number, number, number]>>> = {
  'walk-front': { hoodie: [40, 10, 40], shirt: [40, 10, 40], jacket: [40, 10, 40], tee: [40, 10, 40], headphones: [17, 9, 41], blazer: [40, 10, 40], tie: [40, 10, 40], polo: [18, 9, 39], waistcoat: [23, 10, 40], trench: [16, 8, 41], quill: [11, 10, 46], satchel: [40, 10, 41], camera: [40, 10, 40], megaphone: [40, 10, 43], apron: [15, 9, 40], labcoat: [40, 10, 40], vest: [17, 10, 40], hivis: [15, 9, 40] },
  'walk-back': { hoodie: [40, 10, 39], shirt: [40, 10, 39], jacket: [40, 10, 39], tee: [40, 10, 39], headphones: [17, 8, 40], blazer: [40, 10, 39], tie: [40, 10, 39], polo: [18, 9, 39], waistcoat: [25, 10, 39], trench: [16, 8, 40], quill: [14, 3, 39], satchel: [40, 9, 39], camera: [40, 10, 39], megaphone: [40, 7, 39], apron: [15, 10, 39], labcoat: [40, 10, 39], vest: [20, 10, 39], hivis: [16, 10, 39] },
  'walk-side': { hoodie: [39, 17, 32], shirt: [39, 18, 32], jacket: [39, 18, 32], tee: [39, 18, 32], headphones: [16, 14, 32], blazer: [39, 18, 32], tie: [39, 18, 33], polo: [17, 18, 39], waistcoat: [22, 13, 44], trench: [16, 10, 42], quill: [14, 11, 42], satchel: [39, 14, 32], camera: [39, 17, 37], megaphone: [39, 13, 32], apron: [15, 12, 36], labcoat: [39, 18, 32], vest: [16, 18, 39], hivis: [15, 12, 42] },
  'type-front': { hoodie: [44, 10, 40], shirt: [44, 10, 40], jacket: [44, 10, 40], tee: [44, 10, 40], headphones: [21, 9, 41], blazer: [44, 10, 40], tie: [44, 10, 40], polo: [22, 9, 40], waistcoat: [27, 10, 40], trench: [20, 8, 41], quill: [15, 10, 46], satchel: [44, 10, 41], camera: [44, 10, 40], megaphone: [44, 10, 43], apron: [19, 9, 40], labcoat: [44, 10, 40], vest: [21, 10, 40], hivis: [19, 9, 40] },
  'type-back': { hoodie: [42, 6, 42], shirt: [42, 6, 42], jacket: [42, 6, 42], tee: [42, 6, 42], headphones: [19, 6, 42], blazer: [42, 6, 42], tie: [42, 6, 42], polo: [20, 6, 42], waistcoat: [27, 6, 42], trench: [18, 6, 42], quill: [16, 3, 42], satchel: [42, 6, 42], camera: [42, 6, 42], megaphone: [42, 6, 42], apron: [17, 6, 42], labcoat: [42, 6, 42], vest: [22, 6, 42], hivis: [18, 6, 42] },
  'sit-front': { hoodie: [44, 10, 40], shirt: [44, 10, 40], jacket: [44, 10, 40], tee: [44, 10, 40], headphones: [21, 9, 41], blazer: [44, 10, 40], tie: [44, 10, 40], polo: [22, 9, 40], waistcoat: [27, 10, 40], trench: [20, 8, 41], quill: [15, 10, 46], satchel: [44, 10, 41], camera: [44, 10, 40], megaphone: [44, 10, 43], apron: [19, 9, 40], labcoat: [44, 10, 40], vest: [21, 10, 40], hivis: [19, 9, 40] },
  'sit-back': { hoodie: [42, 8, 40], shirt: [42, 8, 40], jacket: [42, 8, 40], tee: [42, 8, 40], headphones: [19, 8, 40], blazer: [42, 8, 40], tie: [42, 8, 40], polo: [20, 8, 40], waistcoat: [27, 8, 40], trench: [18, 8, 40], quill: [16, 3, 40], satchel: [42, 8, 40], camera: [42, 8, 40], megaphone: [42, 7, 40], apron: [17, 8, 40], labcoat: [42, 8, 40], vest: [22, 8, 40], hivis: [18, 8, 40] },
  'sip-front': { hoodie: [44, 10, 40], shirt: [44, 10, 40], jacket: [44, 10, 40], tee: [44, 10, 40], headphones: [21, 9, 41], blazer: [44, 10, 40], tie: [44, 10, 40], polo: [22, 9, 40], waistcoat: [27, 10, 40], trench: [20, 8, 41], quill: [15, 10, 46], satchel: [44, 10, 41], camera: [44, 10, 40], megaphone: [44, 10, 43], apron: [19, 9, 40], labcoat: [44, 10, 40], vest: [21, 10, 40], hivis: [19, 9, 40] },
  'chair-front': { hoodie: [39, 10, 40], shirt: [39, 10, 40], jacket: [39, 10, 40], tee: [39, 10, 40], headphones: [16, 9, 41], blazer: [39, 10, 40], tie: [39, 10, 40], polo: [17, 9, 40], waistcoat: [22, 10, 40], trench: [15, 8, 41], quill: [10, 10, 46], satchel: [39, 10, 41], camera: [39, 10, 40], megaphone: [39, 10, 43], apron: [14, 9, 40], labcoat: [39, 10, 40], vest: [16, 10, 40], hivis: [14, 9, 40] },
  'sofa-front': { hoodie: [44, 10, 40], shirt: [44, 10, 40], jacket: [44, 10, 40], tee: [44, 10, 40], headphones: [21, 9, 41], blazer: [44, 10, 40], tie: [44, 10, 40], polo: [22, 9, 40], waistcoat: [27, 10, 40], trench: [20, 8, 41], quill: [15, 10, 46], satchel: [44, 10, 41], camera: [44, 10, 40], megaphone: [44, 10, 43], apron: [19, 9, 40], labcoat: [44, 10, 40], vest: [21, 10, 40], hivis: [19, 9, 40] },
  'sofa-side': { hoodie: [42, 16, 46], shirt: [42, 17, 46], jacket: [42, 17, 46], tee: [42, 17, 46], headphones: [19, 15, 46], blazer: [42, 17, 46], tie: [42, 17, 46], polo: [20, 17, 46], waistcoat: [25, 13, 46], trench: [19, 10, 46], quill: [17, 11, 46], satchel: [42, 16, 46], camera: [42, 17, 46], megaphone: [42, 14, 46], apron: [18, 12, 46], labcoat: [42, 17, 46], vest: [19, 17, 46], hivis: [18, 12, 46] },
  'carry-front': { hoodie: [40, 10, 40], shirt: [40, 10, 40], jacket: [40, 10, 40], tee: [40, 10, 40], headphones: [17, 9, 41], blazer: [40, 10, 40], tie: [40, 10, 40], polo: [18, 9, 40], waistcoat: [23, 10, 40], trench: [16, 8, 41], quill: [11, 10, 46], satchel: [40, 10, 41], camera: [40, 10, 40], megaphone: [40, 10, 43], apron: [15, 9, 40], labcoat: [40, 10, 40], vest: [17, 10, 40], hivis: [15, 9, 40] },
  'carry-side': { hoodie: [39, 17, 32], shirt: [39, 18, 32], jacket: [39, 18, 32], tee: [39, 18, 32], headphones: [16, 14, 32], blazer: [39, 18, 32], tie: [39, 18, 33], polo: [17, 18, 39], waistcoat: [22, 13, 44], trench: [16, 10, 42], quill: [14, 11, 42], satchel: [39, 14, 32], camera: [39, 17, 37], megaphone: [39, 13, 32], apron: [15, 12, 36], labcoat: [39, 18, 32], vest: [16, 18, 39], hivis: [15, 12, 42] },
};
/** What a kind of top wears on the head (public/town/agents/worn/<kind>.png, in a head's three cells): whether it is a `hat`,
 *  which hides the hair above it, and its box toward the viewer in walk-front's first frame, as HEADS gives a head's. */
export const WORN: Record<string, { hat: boolean; box: readonly [number, number, number, number] }> = {
  headphones: { hat: false, box: [9, 17, 41, 39] },
  polo: { hat: false, box: [9, 18, 39, 42] },
  vest: { hat: false, box: [10, 17, 39, 42] },
  waistcoat: { hat: false, box: [10, 23, 39, 38] },
  apron: { hat: true, box: [9, 15, 33, 30] },
  hivis: { hat: true, box: [9, 15, 39, 28] },
  trench: { hat: true, box: [8, 16, 41, 29] },
  quill: { hat: true, box: [11, 11, 46, 29] },
};
/** Each person's head alone, toward the viewer in walk-front's first frame, as [left, top, right, bottom] (right and bottom past
 *  its last), in sheet pixels. */
export const HEADS: readonly (readonly [number, number, number, number])[] = [[10, 18, 38, 47], [9, 18, 40, 52], [9, 16, 40, 45], [10, 18, 38, 46], [10, 18, 38, 45], [10, 18, 38, 45], [10, 18, 38, 45], [9, 17, 39, 45], [10, 18, 38, 45], [11, 18, 37, 54], [10, 13, 38, 45], [8, 18, 39, 45], [10, 17, 38, 45], [9, 17, 40, 45], [10, 18, 38, 46], [10, 18, 38, 50], [10, 18, 38, 55], [10, 18, 38, 45]];
