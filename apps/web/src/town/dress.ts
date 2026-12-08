// The agents' people (tools/sprites/looks.py): the one figure of the pose sheets in a person's skin tone, with their clothes and hair over
// it, made once per sheet and look as one picture.
/** Where the pose sheets and their layers are. */
export const DIR = `${import.meta.env.BASE_URL}town/agents/`;

/** How many times a dressed sheet is enlarged, square pixels kept, before the graphics card scales it smoothly: a whole number, so
 *  its lines keep one width. */
export const UP = 4;

/** The people, each in their own clothes; the looks past them are one's head in another's clothes. */
const OWN = 13;
/** The looks past OWN: [whose head (skin and hair), whose clothes], as the agents have been drawn. */
const MIXED: readonly (readonly [number, number])[] = [
  [0, 5],
  [5, 4],
  [6, 12],
  [12, 2],
  [7, 10],
  [10, 11],
  [11, 3],
  [3, 7],
  [8, 9],
  [9, 8],
  [1, 6],
  [2, 1],
];

/** Whose head and whose clothes look `look` wears. */
export function dressOf(look: number): { head: number; clothes: number } {
  const n = OWN + MIXED.length;
  const l = ((Math.floor(look) % n) + n) % n;
  if (l < OWN) return { head: l, clothes: l };
  const [head, clothes] = MIXED[l - OWN];
  return { head, clothes };
}

/** One person's skin: each base skin colour (#rrggbb) to theirs. */
type Tones = Readonly<Record<string, string>>;

const rgbOf = (hex: string) => parseInt(hex.slice(1), 16);

/** RGBA pixels with each colour of `tones` swapped, in place. */
export function swapSkin(px: Uint8ClampedArray, tones: Tones) {
  const to = new Map(Object.entries(tones).map(([a, b]) => [rgbOf(a), rgbOf(b)]));
  for (let i = 0; i < px.length; i += 4) {
    if (px[i + 3] === 0) continue;
    const c = to.get((px[i] << 16) | (px[i + 1] << 8) | px[i + 2]);
    if (c === undefined) continue;
    [px[i], px[i + 1], px[i + 2]] = [c >> 16, (c >> 8) & 255, c & 255];
  }
}

let skins: Promise<readonly Tones[]> | null = null;
/** The people's skin tones, asked once; asked again after a failure. */
const skinsOf = () =>
  (skins ??= fetch(`${DIR}skin.json`)
    .then((r) => {
      if (!r.ok) throw new Error(`skin.json: ${r.status}`);
      return r.json() as Promise<Tones[]>;
    })
    .catch((e: unknown) => {
      skins = null;
      throw e;
    }));

const imageOf = (url: string) =>
  new Promise<HTMLImageElement>((ok, fail) => {
    const img = new Image();
    img.onload = () => ok(img);
    img.onerror = () => fail(new Error(`no sheet ${url}`));
    img.src = url;
  });

/** The pose sheet at `url` (one of DIR's, as walk-front.png or type-front-over.png) worn by look `look`: the base in its head's skin
 *  tone, then its clothes, then its hair (no hair on a layer over a desk), enlarged UP times. */
export async function dressed(url: string, look: number): Promise<HTMLCanvasElement> {
  const name = url.slice(DIR.length, -'.png'.length);
  const { head, clothes } = dressOf(look);
  const layers = [`clothes-${clothes}-${name}`, ...(name.endsWith('-over') ? [] : [`hair-${head}-${name}`])];
  const [tones, base, ...over] = await Promise.all([skinsOf(), imageOf(url), ...layers.map((l) => imageOf(`${DIR}${l}.png`))]);
  const canvas = document.createElement('canvas');
  [canvas.width, canvas.height] = [base.naturalWidth, base.naturalHeight];
  const g = canvas.getContext('2d', { willReadFrequently: true });
  if (!g) throw new Error('no 2d canvas');
  g.drawImage(base, 0, 0);
  const px = g.getImageData(0, 0, canvas.width, canvas.height);
  swapSkin(px.data, tones[head] ?? {});
  g.putImageData(px, 0, 0);
  for (const layer of over) g.drawImage(layer, 0, 0);
  const big = document.createElement('canvas');
  [big.width, big.height] = [canvas.width * UP, canvas.height * UP];
  const b = big.getContext('2d');
  if (!b) throw new Error('no 2d canvas');
  b.imageSmoothingEnabled = false;
  b.drawImage(canvas, 0, 0, big.width, big.height);
  return big;
}
