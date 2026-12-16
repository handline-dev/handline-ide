// What each agent is drawn as: its look, the colours that dress the shared figure in it, and where its face is. Apart from what draws it,
// so any screen of any app draws the same person.
import type { AgentLook } from '@handline/client';
import { BOTTOMS, HEADS, PEOPLE, TOPS, type Swaps } from '#src/figures.gen.ts';

export const hashOf = (key: string) => [...key].reduce((n, ch) => (n * 31 + ch.charCodeAt(0)) >>> 0, 7);

const AT = new Map(PEOPLE.map((p, i) => [p.head, i]));
/** Which of the people look `look`'s head is of; the first for a head not known here. */
export const headOf = (look: AgentLook): number => AT.get(look.head) ?? 0;

/** The founder's own figure, drawn in its own clothes: a head only the founder has, and the colours nearest them, which leave them as drawn. */
export const OWN: AgentLook = { head: 'own', top: 'navy', bottom: 'charcoal' };

/** `look` as one word, as its setting keeps it: its kind of top last, unless it is the sweater. */
export const lookKey = ({ head, top, bottom, kind }: AgentLook) => `${head}/${top}/${bottom}${kind ? `/${kind}` : ''}`;

/** What an agent is drawn as: the look its daemon keeps for it; with none yet, or one not known here (a joined cluster's on another version), a person by its key. */
export function lookOf({ key, look }: { key: string; look?: AgentLook }): AgentLook {
  return look && AT.has(look.head) ? look : PEOPLE[hashOf(key) % PEOPLE.length];
}

/** Each agent's look by its key, as lookOf says. */
export const looksOf = (agents: readonly { key: string; look?: AgentLook }[]): Map<string, AgentLook> =>
  new Map(agents.map((a) => [a.key, lookOf(a)]));

/** What each of the body's colours becomes in `look`; a colour not known here leaves the body's own. */
export const coloursOf = (look: AgentLook) => [...(TOPS[look.top] ?? []), ...(BOTTOMS[look.bottom] ?? []), ...PEOPLE[headOf(look)].skin];

/** Colours swapped for others in `d`, the bytes of a picture's pixels (red, green, blue and alpha in turn), in place; a clear pixel is left. */
export function swapColours(d: Uint8Array | Uint8ClampedArray, colours: Swaps): void {
  const swap = new Map(colours);
  for (let i = 0; i < d.length; i += 4) {
    if (!d[i + 3]) continue;
    const to = swap.get((d[i] << 16) | (d[i + 1] << 8) | d[i + 2]);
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

/** The square, in sheet pixels, round look `look`'s whole head with a pixel to spare, or `whole` false round its face, down to the chin. */
export function faceSquare(look: AgentLook, { whole }: { whole: boolean }): [number, number, number] {
  const [l, t, r, b] = HEADS[headOf(look)];
  const [mid, side] = [(l + r) / 2, Math.max(r - l, b - t)];
  if (whole) return [mid - side / 2 - 1, t - 1, side + 2];
  const face = Math.round(side * FACE_PART);
  return [mid - face / 2, b - face, face];
}
