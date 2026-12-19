// The agents' people (tools/sprites/people.py): one body every person shares, a sheet a pose, and a look's head and colours, put
// together here when it is first drawn.
import type { AgentLook } from '@handline/client';
import {
  coloursOf,
  headOf,
  KINDS,
  LEGS,
  ownColoursOf,
  PEOPLE,
  POSES,
  skinOf,
  swapColours,
  underHat,
  WORN,
  type Swaps,
} from '@handline/app-core/look';
import { tapped } from '#src/town/taps.ts';

/** Where the pictures are: body/<pose>.png, the shared body in its sweater, body/<kind>/<pose>.png the same in another kind of top,
 *  heads/<name>.png, a person's head toward us, away and to the left, in the key colours of any skin, and worn/<kind>.png, what a kind of
 *  top wears on it, in the same three cells. */
export const DIR = `${import.meta.env.BASE_URL}town/agents/`;

/** The founder's own figure (app-core's OWN), each pixel drawn OWN_UP times as big: standing, left foot, right foot, for down, up and left. */
export const OWN_URL = `${import.meta.env.BASE_URL}town/founder.png`;
const OWN_UP = 3;
/** How many times a sheet is enlarged, square pixels kept, before the graphics card scales it smoothly: a whole number, so its lines
 *  keep one width. */
export const UP = 4;

const CELL_W = 48;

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

/** `colours` swapped in rows `from` to before `to` of `g`'s canvas. */
function recolour(g: CanvasRenderingContext2D, colours: Swaps, [from, to]: readonly [number, number]) {
  if (!colours.length) return;
  const px = g.getImageData(0, from, g.canvas.width, to - from);
  swapColours(px.data, colours);
  g.putImageData(px, 0, from);
}

/** The founder's own figure in look `look`'s colours, its own ones left as drawn. */
async function ownWorn(look: AgentLook): Promise<HTMLCanvasElement> {
  const img = await imageOf(OWN_URL);
  const [c, g] = canvasOf(img.naturalWidth / OWN_UP, img.naturalHeight / OWN_UP, { read: true });
  g.imageSmoothingEnabled = false;
  g.drawImage(img, 0, 0, c.width, c.height);
  const { jacket, trousers } = ownColoursOf(look);
  recolour(g, jacket, [0, c.height]);
  recolour(g, trousers, LEGS);
  return c;
}

const nameOf = (url: string) => url.slice(DIR.length).replace(/\.png$/, '');

/** The body of DIR's pose sheet at `url` (as walk-front.png) in look `look`'s kind of top and colours, without a head. */
async function clothed(url: string, look: AgentLook): Promise<HTMLCanvasElement> {
  const kind = look.kind && KINDS.includes(look.kind) ? `${look.kind}/` : '';
  const body = await imageOf(`${DIR}body/${kind}${nameOf(url)}.png`);
  const [own, o] = canvasOf(body.naturalWidth, body.naturalHeight, { read: true });
  o.drawImage(body, 0, 0);
  recolour(o, coloursOf(look), [0, own.height]);
  return own;
}

/** The picture at `url` with `colours` swapped in it. */
async function painted(url: string, colours: Swaps): Promise<[HTMLCanvasElement, CanvasRenderingContext2D]> {
  const img = await imageOf(url);
  const [c, g] = canvasOf(img.naturalWidth, img.naturalHeight, { read: true });
  g.drawImage(img, 0, 0);
  recolour(g, colours, [0, c.height]);
  return [c, g];
}

/** Look `look`'s head toward us, away and to the left, in its skin, with what its kind of top wears on it. */
async function headed(look: AgentLook): Promise<HTMLCanvasElement> {
  const worn = look.kind ? WORN[look.kind] : undefined;
  const [[head, h], on] = await Promise.all([
    painted(`${DIR}heads/${PEOPLE[headOf(look)].head}.png`, skinOf(look)),
    worn && painted(`${DIR}worn/${look.kind}.png`, []),
  ]);
  if (!on) return head;
  const [layer, l] = on;
  if (worn?.hat) {
    const px = h.getImageData(0, 0, head.width, head.height);
    underHat(px.data, l.getImageData(0, 0, layer.width, layer.height).data, { width: head.width, cell: CELL_W });
    h.putImageData(px, 0, 0);
  }
  h.drawImage(layer, 0, 0);
  return head;
}

/** The pose sheet at `url` (DIR's, as walk-front.png, or the founder's own) as look `look` wears it, at the sheet's own size: the body in their colours, their
 *  head and what it wears on its neck in each frame, and what the body holds over its head (a mug lifted to the mouth) drawn over it again;
 *  a typing pose made into its frames (taps.ts). */
export async function worn(url: string, look: AgentLook): Promise<HTMLCanvasElement> {
  if (url === OWN_URL) return ownWorn(look);
  const pose = POSES[nameOf(url)];
  if (!pose) throw new Error(`no agents' sheet ${nameOf(url)}`);
  const [own, head] = await Promise.all([clothed(url, look), headed(look)]);
  const [sheet, g] = canvasOf(own.width, own.height, { read: false });
  g.drawImage(own, 0, 0);
  const hh = head.height;
  pose.frames.forEach(([face, top, cover], i) => {
    const x = i * CELL_W;
    g.save();
    if (pose.right) g.setTransform(-1, 0, 0, 1, 2 * x + CELL_W, 0);
    g.drawImage(head, face * CELL_W, 0, CELL_W, hh, x, top, CELL_W, hh);
    g.restore();
    if (cover) g.drawImage(own, x, 0, CELL_W, cover, x, 0, CELL_W, cover);
  });
  return tapped(nameOf(url), sheet);
}

/** The pose sheet at `url` as look `look` wears it, enlarged UP times. */
export async function dressed(url: string, look: AgentLook): Promise<HTMLCanvasElement> {
  const sheet = await worn(url, look);
  const [big, b] = canvasOf(sheet.width * UP, sheet.height * UP, { read: false });
  b.imageSmoothingEnabled = false;
  b.drawImage(sheet, 0, 0, big.width, big.height);
  return big;
}
