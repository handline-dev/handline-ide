// What each agent is drawn as: its look, the colours that dress the shared figure in it, and where its face is. Apart from what draws it,
// so any screen of any app draws the same person.
import type { AgentLook } from '@handline/client';
import { BOTTOMS, HEADS, KINDS, PEOPLE, SKINS, TOPS, WORN, type Swaps } from '#src/figures.gen.ts';

export const hashOf = (key: string) => [...key].reduce((n, ch) => (n * 31 + ch.charCodeAt(0)) >>> 0, 7);

const AT = new Map(PEOPLE.map((p, i) => [p.head, i]));
/** Which of the people look `look`'s head is of; the first for a head not known here. */
export const headOf = (look: AgentLook): number => AT.get(look.head) ?? 0;

/** The founder's own figure, drawn in its own clothes: a head only the founder has, and the colours nearest them, which leave them as drawn. */
export const OWN: AgentLook = { head: 'own', top: 'navy', bottom: 'charcoal' };

/** `look` as one word, as its setting keeps it: then its kind of top, unless it is the sweater, and its skin, unless it is the head's own. */
export const lookKey = ({ head, top, bottom, kind, skin }: AgentLook) => [head, top, bottom, kind, skin].filter(Boolean).join('/');

/** The look `key` is of, as lookKey writes it; a part not known here is left out. */
export function lookFrom(key: string): AgentLook {
  const [head, top, bottom, ...rest] = key.split('/');
  const [kind, skin] = [rest.find((r) => KINDS.includes(r)), rest.find((r) => Object.hasOwn(SKINS, r))];
  return { head, top, bottom, ...(kind && { kind }), ...(skin && { skin }) };
}

/** What an agent is drawn as: the look its daemon keeps for it; with none yet, or one not known here (a joined cluster's on another version), a person by its key. */
export function lookOf({ key, look }: { key: string; look?: AgentLook }): AgentLook {
  return look && drawable(look) ? look : PEOPLE[hashOf(key) % PEOPLE.length];
}

/** Whether `look` is one this app draws: a head of the people, or the founder's own figure, in a top and bottom colour known here. */
export const drawable = ({ head, top, bottom }: AgentLook): boolean =>
  (AT.has(head) || head === OWN.head) && Object.hasOwn(TOPS, top) && Object.hasOwn(BOTTOMS, bottom);

/** Each agent's look by its key, as lookOf says. */
export const looksOf = (agents: readonly { key: string; look?: AgentLook }[]): Map<string, AgentLook> =>
  new Map(agents.map((a) => [a.key, lookOf(a)]));

/** What each of a head's colours, and of the body's hands, becomes in `look`: its skin, the head's own when it names none known here. */
export function skinOf(look: AgentLook): Swaps {
  const person = PEOPLE[headOf(look)];
  // A dark skin darkens the features itself: what comes later holds.
  return [...person.features, ...((look.skin && SKINS[look.skin]) || person.ownSkin)];
}

/** What each of the body's colours becomes in `look`; a colour not known here leaves the body's own. */
export const coloursOf = (look: AgentLook) => [...(TOPS[look.top] ?? []), ...(BOTTOMS[look.bottom] ?? []), ...skinOf(look)];

/** The hair above a hat hidden: in each column of `hat`, the pixels of `head` over its topmost one cleared; a column it does not cover
 *  goes by the nearest one it does in the same cell, so no tip of a bun is left beside the brim. Both are the bytes of pictures `width`
 *  pixels wide, in cells `cell` wide. */
export function underHat(head: Uint8ClampedArray, hat: Uint8ClampedArray, { width, cell }: { width: number; cell: number }): void {
  const topOf = (x: number) => {
    let y = 0;
    while (y * width < hat.length / 4 && !hat[(y * width + x) * 4 + 3]) y++;
    return y;
  };
  for (let left = 0; left < width; left += cell) {
    const columns = Array.from({ length: cell }, (_, i) => ({ x: left + i, top: topOf(left + i) }));
    const covered = columns.filter(({ top }) => top * width < hat.length / 4);
    if (!covered.length) continue;
    for (const { x } of columns) {
      const { top } = covered.reduce((a, b) => (Math.abs(b.x - x) < Math.abs(a.x - x) ? b : a));
      for (let y = 0; y < top; y++) head[(y * width + x) * 4 + 3] = 0;
    }
  }
}

/** How far a channel may be from a colour's own and still count as it: a browser that guards against fingerprinting nudges the colours
 *  a canvas gives back by a step or two, and a pixel it nudged would otherwise stay in the key colour, a dot in a sweater or a face. */
const NUDGE = 3;

/** Colours swapped for others in `d`, the bytes of a picture's pixels (red, green, blue and alpha in turn), in place; a clear pixel is left,
 *  and a colour within NUDGE of one swapped counts as it. */
export function swapColours(d: Uint8Array | Uint8ClampedArray, colours: Swaps): void {
  const swap = new Map(colours);
  const keys = [...swap].map(([from, to]) => ({ r: from >> 16, g: (from >> 8) & 0xff, b: from & 0xff, to }));
  for (let i = 0; i < d.length; i += 4) {
    if (!d[i + 3]) continue;
    const [r, g, b] = [d[i], d[i + 1], d[i + 2]];
    const to =
      swap.get((r << 16) | (g << 8) | b) ??
      keys.find((k) => Math.abs(k.r - r) <= NUDGE && Math.abs(k.g - g) <= NUDGE && Math.abs(k.b - b) <= NUDGE)?.to;
    if (to === undefined) continue;
    [d[i], d[i + 1], d[i + 2]] = [to >> 16, (to >> 8) & 0xff, to & 0xff];
  }
}

/** The shades of the founder's own figure's jacket and trousers, lightest first, as TOPS and BOTTOMS list theirs. */
const JACKET = [[0x224372, 0x204271], [0x162a4b, 0x172b4c, 0x1e365a], [0x101d32, 0x0f1c31], [0x09111f, 0x09101d]]; // prettier-ignore
const TROUSERS = [
  [0x474746, 0x474747],
  [0x333333, 0x383939],
  [0x1a1919, 0x282828],
];
/** The rows of that figure's cell its trousers are in: its hair and its shoes are of the same shades. */
export const LEGS = [56, 74] as const;

/** Each of `shades` as `colours` has it, the same place along. */
const shaded = (shades: readonly (readonly number[])[], colours: Swaps): Swaps =>
  colours.flatMap(([, to], i) => shades[i].map((from) => [from, to] as const));

/** What the founder's own figure's jacket and trousers become in `look`; none for the colour they are drawn in. */
export const ownColoursOf = (look: AgentLook): { jacket: Swaps; trousers: Swaps } => ({
  jacket: look.top === OWN.top ? [] : shaded(JACKET, TOPS[look.top] ?? []),
  trousers: look.bottom === OWN.bottom ? [] : shaded(TROUSERS, BOTTOMS[look.bottom] ?? []),
});

/** How much of its head's size the square round a face takes, from the hair over the brow to the chin: what reads at a tab's size. */
const FACE_PART = 0.72;

/** The square, in sheet pixels, round look `look`'s whole head and what it wears with a pixel to spare, or `whole` false round its face,
 *  down to the chin. */
export function faceSquare(look: AgentLook, { whole }: { whole: boolean }): [number, number, number] {
  const head = HEADS[headOf(look)];
  const worn = WORN[look.kind ?? '']?.box ?? head;
  if (whole) {
    const [l, t] = [Math.min(head[0], worn[0]), Math.min(head[1], worn[1])];
    const [r, b] = [Math.max(head[2], worn[2]), Math.max(head[3], worn[3])];
    const side = Math.max(r - l, b - t);
    return [(l + r) / 2 - side / 2 - 1, t - 1, side + 2];
  }
  const [l, t, r, b] = head;
  const [mid, side] = [(l + r) / 2, Math.max(r - l, b - t)];
  const face = Math.round(side * FACE_PART);
  return [mid - face / 2, b - face, face];
}
