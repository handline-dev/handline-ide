// The agents' people (tools/sprites/people.py): one body every person shares, a sheet a pose, and a look's head and colours, put
// together here when it is first drawn.
import type { AgentLook } from '@handline/client';
import { BOTTOMS, PEOPLE, POSES, TOPS } from '#src/town/figures.gen.ts';
import { headOf } from '#src/town/sheet.ts';

/** Where the pictures are: body/<pose>.png, the shared body, and heads/<name>.png, a person's head toward us, away and to the left. */
export const DIR = `${import.meta.env.BASE_URL}town/agents/`;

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

/** `body` in a look's colours: each of its colours in `colours` swapped for theirs. */
function recoloured(body: HTMLImageElement, colours: readonly (readonly [number, number])[]): HTMLCanvasElement {
  const [c, g] = canvasOf(body.naturalWidth, body.naturalHeight, { read: true });
  g.drawImage(body, 0, 0);
  const px = g.getImageData(0, 0, c.width, c.height);
  const swap = new Map(colours);
  const d = px.data;
  for (let i = 0; i < d.length; i += 4) {
    if (!d[i + 3]) continue;
    const to = swap.get((d[i] << 16) | (d[i + 1] << 8) | d[i + 2]);
    if (to === undefined) continue;
    [d[i], d[i + 1], d[i + 2]] = [to >> 16, (to >> 8) & 0xff, to & 0xff];
  }
  g.putImageData(px, 0, 0);
  return c;
}

/** The pose sheet at `url` (DIR's, as walk-front.png) as look `look` wears it, at the sheet's own size: the body in their colours, their
 *  head on its neck in each frame, and what the body holds over its head (a mug lifted to the mouth) drawn over it again. */
export async function worn(url: string, look: AgentLook): Promise<HTMLCanvasElement> {
  const name = url.slice(DIR.length).replace(/\.png$/, '');
  const pose = POSES[name];
  if (!pose) throw new Error(`no agents' sheet ${name}`);
  const [body, head] = await Promise.all([imageOf(`${DIR}body/${name}.png`), imageOf(`${DIR}heads/${PEOPLE[headOf(look)].head}.png`)]);
  const own = recoloured(body, coloursOf(look));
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
