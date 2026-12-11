// The agents' people (tools/sprites/people.py): one body every person shares, a sheet a pose, and a look's head and colours, put
// together here when it is first drawn.
import type { AgentLook } from '@handline/client';
import { BOTTOMS, KINDS, PEOPLE, POSES, TOPS } from '#src/town/figures.gen.ts';
import { headOf, OWN } from '#src/town/sheet.ts';

/** Where the pictures are: body/<pose>.png, the shared body in its sweater, body/<kind>/<pose>.png the same in another kind of top, and
 *  heads/<name>.png, a person's head toward us, away and to the left. */
export const DIR = `${import.meta.env.BASE_URL}town/agents/`;

/** The founder's own figure (sheet.ts OWN), each pixel drawn OWN_UP times as big: standing, left foot, right foot, for down, up and left. */
export const OWN_URL = `${import.meta.env.BASE_URL}town/founder.png`;
const OWN_UP = 3;
/** Its jacket's shades and its trousers', lightest first, as TOPS and BOTTOMS list theirs. */
const JACKET = [[0x224372, 0x204271], [0x162a4b, 0x172b4c, 0x1e365a], [0x101d32, 0x0f1c31], [0x09111f, 0x09101d]]; // prettier-ignore
const TROUSERS = [
  [0x474746, 0x474747],
  [0x333333, 0x383939],
  [0x1a1919, 0x282828],
];
/** The rows of its cell its trousers are in: its hair and its shoes are of the same shades. */
const LEGS = [56, 74] as const;

/** How many times a sheet is enlarged, square pixels kept, before the graphics card scales it smoothly: a whole number, so its lines
 *  keep one width. */
export const UP = 4;

const CELL_W = 48;

/** What each of the body's colours becomes in `look`; a colour not known here leaves the body's own. */
export const coloursOf = (look: AgentLook) => [...(TOPS[look.top] ?? []), ...(BOTTOMS[look.bottom] ?? []), ...PEOPLE[headOf(look)].skin];

const images = new Map<string, Promise<HTMLImageElement>>();

function imageOf(url: string): Promise<HTMLImageElement> {
  let img = images.get(url);
  if (!img) {
    img = new Promise<HTMLImageElement>((ok, fail) => {
      const i = new Image();
      i.onload = () => ok(i);
      i.onerror = () => fail(new Error(`no picture ${url}`));
      i.src = url;
    });
    img.catch(() => images.delete(url));
    images.set(url, img);
  }
  return img;
}

function canvasOf(w: number, h: number, { read }: { read: boolean }): [HTMLCanvasElement, CanvasRenderingContext2D] {
  const c = Object.assign(document.createElement('canvas'), { width: w, height: h });
  const g = c.getContext('2d', { willReadFrequently: read });
  if (!g) throw new Error('no 2d canvas');
  return [c, g];
}

type Swaps = readonly (readonly [number, number])[];

/** Colours swapped for others in rows `from` to before `to` of `g`'s canvas. */
function recolour(g: CanvasRenderingContext2D, colours: Swaps, [from, to]: readonly [number, number]) {
  const px = g.getImageData(0, from, g.canvas.width, to - from);
  const swap = new Map(colours);
  const d = px.data;
  for (let i = 0; i < d.length; i += 4) {
    if (!d[i + 3]) continue;
    const to = swap.get((d[i] << 16) | (d[i + 1] << 8) | d[i + 2]);
    if (to === undefined) continue;
    [d[i], d[i + 1], d[i + 2]] = [to >> 16, (to >> 8) & 0xff, to & 0xff];
  }
  g.putImageData(px, 0, from);
}

/** Each of `shades` as `colours` has it, the same place along. */
const shaded = (shades: readonly (readonly number[])[], colours: Swaps): Swaps =>
  colours.flatMap(([, to], i) => shades[i].map((from) => [from, to] as const));

/** The founder's own figure in look `look`'s colours, its own ones left as drawn. */
async function ownWorn(look: AgentLook): Promise<HTMLCanvasElement> {
  const img = await imageOf(OWN_URL);
  const [c, g] = canvasOf(img.naturalWidth / OWN_UP, img.naturalHeight / OWN_UP, { read: true });
  g.imageSmoothingEnabled = false;
  g.drawImage(img, 0, 0, c.width, c.height);
  if (look.top !== OWN.top) recolour(g, shaded(JACKET, TOPS[look.top] ?? []), [0, c.height]);
  if (look.bottom !== OWN.bottom) recolour(g, shaded(TROUSERS, BOTTOMS[look.bottom] ?? []), LEGS);
  return c;
}

const nameOf = (url: string) => url.slice(DIR.length).replace(/\.png$/, '');

/** The body of DIR's pose sheet at `url` (as walk-front.png) in look `look`'s kind of top and colours, without a head. */
export async function clothed(url: string, look: AgentLook): Promise<HTMLCanvasElement> {
  const kind = look.kind && KINDS.includes(look.kind) ? `${look.kind}/` : '';
  const body = await imageOf(`${DIR}body/${kind}${nameOf(url)}.png`);
  const [own, o] = canvasOf(body.naturalWidth, body.naturalHeight, { read: true });
  o.drawImage(body, 0, 0);
  recolour(o, coloursOf(look), [0, own.height]);
  return own;
}

/** The pose sheet at `url` (DIR's, as walk-front.png, or the founder's own) as look `look` wears it, at the sheet's own size: the body in their colours, their
 *  head on its neck in each frame, and what the body holds over its head (a mug lifted to the mouth) drawn over it again. */
export async function worn(url: string, look: AgentLook): Promise<HTMLCanvasElement> {
  if (url === OWN_URL) return ownWorn(look);
  const pose = POSES[nameOf(url)];
  if (!pose) throw new Error(`no agents' sheet ${nameOf(url)}`);
  const [own, head] = await Promise.all([clothed(url, look), imageOf(`${DIR}heads/${PEOPLE[headOf(look)].head}.png`)]);
  const [sheet, g] = canvasOf(own.width, own.height, { read: false });
  g.drawImage(own, 0, 0);
  const hh = head.naturalHeight;
  pose.frames.forEach(([face, top, cover], i) => {
    const x = i * CELL_W;
    g.save();
    if (pose.right) g.setTransform(-1, 0, 0, 1, 2 * x + CELL_W, 0);
    g.drawImage(head, face * CELL_W, 0, CELL_W, hh, x, top, CELL_W, hh);
    g.restore();
    if (cover) g.drawImage(own, x, 0, CELL_W, cover, x, 0, CELL_W, cover);
  });
  return sheet;
}

/** The pose sheet at `url` as look `look` wears it, enlarged UP times. */
export async function dressed(url: string, look: AgentLook): Promise<HTMLCanvasElement> {
  const sheet = await worn(url, look);
  const [big, b] = canvasOf(sheet.width * UP, sheet.height * UP, { read: false });
  b.imageSmoothingEnabled = false;
  b.drawImage(sheet, 0, 0, big.width, big.height);
  return big;
}
