// Where a room's objects fall on its picture, from their blocks' corners as the camera projects them: nothing is read back from the drawing.
import { Vector3 } from 'three';
import type { Box } from '#src/town/people.ts';
import type { Block } from '#src/town/room.ts';
import type { Seen } from '#src/town/scene3d.ts';

type ToPixel = (x: number, y: number, z: number) => [number, number];

/** Where a block stands, in metres. */
type Solid = Pick<Block, 'from' | 'to'>;

const cornersOf = (b: Solid): [number, number, number][] =>
  [b.from[0], b.to[0]].flatMap((x) =>
    [b.from[1], b.to[1]].flatMap((y) => [b.from[2], b.to[2]].map((z): [number, number, number] => [x, y, z])),
  );

/** The box in picture pixels round `blocks` as `toPixel` puts them, a pixel more each way. */
export function boxAround(blocks: readonly Solid[], toPixel: ToPixel): Box {
  let [x0, y0, x1, y1] = [Infinity, Infinity, -Infinity, -Infinity];
  for (const b of blocks)
    for (const [x, y, z] of cornersOf(b)) {
      const [px, py] = toPixel(x, y, z);
      [x0, y0, x1, y1] = [Math.min(x0, px), Math.min(y0, py), Math.max(x1, px), Math.max(y1, py)];
    }
  return { x: x0 - 1, y: y0 - 1, w: x1 - x0 + 2, h: y1 - y0 + 2 };
}

/** The box of the pixels whose middles `blocks` cover as `toPixel` puts them, as the graphics card fills them. */
export function pixelsOf(blocks: readonly Block[], toPixel: ToPixel): Box {
  const { x, y, w, h } = boxAround(blocks, toPixel);
  const [x0, y0, x1, y1] = [Math.round(x + 1), Math.round(y + 1), Math.round(x + w - 1), Math.round(y + h - 1)];
  return { x: x0, y: y0, w: x1 - x0, h: y1 - y0 };
}

/** Every tagged object's box on the picture and its nearest depth: an object is every block of the parts a tag is on. */
export function tagsOf(blocks: readonly Block[], frame: Seen): Map<string, { box: Box; near: number }> {
  const parts = new Map<string, Block[]>();
  blocks.forEach((b, i) => {
    const key = b.part ?? `#${i}`;
    parts.set(key, [...(parts.get(key) ?? []), b]);
  });
  const byTag = new Map<string, Block[]>();
  for (const part of parts.values())
    for (const tag of new Set(part.map((b) => b.tag).filter((t): t is string => !!t))) byTag.set(tag, [...(byTag.get(tag) ?? []), ...part]);
  const toCamera = frame.camera.matrixWorldInverse;
  const depthOf = ([x, y, z]: [number, number, number]) => -new Vector3(x, y, z).applyMatrix4(toCamera).z;
  return new Map(
    [...byTag].map(([tag, list]) => {
      return [tag, { box: pixelsOf(list, frame.toPixel), near: Math.min(...list.flatMap(cornersOf).map(depthOf)) }];
    }),
  );
}

/** For each of `w` pixel columns, the topmost row `blocks` cover as projected; `h` where they cover none. A box projects to the hull of its
 *  corners, so each column's top is the hull's upper edge there. */
export function topsOf({ blocks, toPixel, w, h }: { blocks: readonly Block[]; toPixel: ToPixel; w: number; h: number }): Int32Array {
  const top = new Int32Array(w).fill(h);
  for (const b of blocks) {
    const hull = hullOf(cornersOf(b).map(([x, y, z]) => toPixel(x, y, z)));
    for (let i = 0; i < hull.length; i++) {
      const [[ax, ay], [bx, by]] = [hull[i], hull[(i + 1) % hull.length]];
      for (let c = Math.max(0, Math.ceil(Math.min(ax, bx) - 0.5)); c < Math.min(w, Math.max(ax, bx) - 0.5); c++) {
        const t = bx === ax ? 0 : (c + 0.5 - ax) / (bx - ax);
        top[c] = Math.min(top[c], Math.max(0, Math.floor(ay + t * (by - ay))));
      }
    }
  }
  return top;
}

/** The convex hull of `points`, in order round it. */
function hullOf(points: [number, number][]): [number, number][] {
  const p = [...points].sort((a, b) => a[0] - b[0] || a[1] - b[1]);
  const cross = (o: [number, number], a: [number, number], b: [number, number]) =>
    (a[0] - o[0]) * (b[1] - o[1]) - (a[1] - o[1]) * (b[0] - o[0]);
  const half = (list: [number, number][]) => {
    const out: [number, number][] = [];
    for (const q of list) {
      while (out.length >= 2 && cross(out[out.length - 2], out[out.length - 1], q) <= 0) out.pop();
      out.push(q);
    }
    return out.slice(0, -1);
  };
  return [...half(p), ...half([...p].reverse())];
}
