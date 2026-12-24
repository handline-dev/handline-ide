// The grounds round an office or the city, so the picture shows it on its lawn: trees, bushes, tufts of grass and flowers scattered at random
// over it, none tall in front, where they would stand over the room. The pieces are CC0 3D models (Kenney Nature Kit, models.gen.ts) drawn
// through the same pass as the office; the lawn itself is drawn under the picture (Lawn.tsx), fading into the page.
import { sizeOf } from '#src/town/kit.ts';
import { MODELS } from '#src/town/models.gen.ts';
import { pen, SLAB, type Kind, type Put, type Room } from '#src/town/room.ts';
import { TREE_H } from '#src/town/view.ts';

/** How far the grounds reach past the walls, in metres. */
export const YARD = 4;
/** How far past the walls pieces stand: out into the lawn's fading edge (Lawn.tsx), so it fades round them. */
export const REACH = YARD - 0.2;

/** Model `name` standing on the ground at (x, z), `tall` metres high; a part coloured like wood is a trunk, the rest leaves. */
function piece({ put, name, at: [x, z], tall }: { put: Put; name: string; at: [number, number]; tall: number }) {
  const [w, h, d] = sizeOf(name);
  const s = tall / h;
  const base = -SLAB;
  (MODELS[name] ?? []).forEach((part, i) => {
    const [r, g, b] = part.colour;
    const kind: Kind = r > g && r > b ? 'trunk' : 'leaf';
    // The kit's own greens are teal and its bark orange: in the office's calmer colours, leaves a shade apart from tree to tree.
    const leafy = g >= r && g >= b;
    const colour = kind === 'trunk' ? BARK : leafy ? LEAVES[Math.floor(hash(x, z) * LEAVES.length)] : part.colour;
    put({
      from: [x - (w * s) / 2, base, z - (d * s) / 2],
      to: [x + (w * s) / 2, base + tall, z + (d * s) / 2],
      kind,
      colour,
      model: [name, i],
      part: `${name}:${x.toFixed(2)},${z.toFixed(2)}`,
    });
  });
}

const BARK: [number, number, number] = [124, 92, 64];
const LEAVES: [number, number, number][] = [
  [86, 146, 72],
  [72, 132, 66],
  [98, 156, 78],
];
const TREES = ['tree_oak', 'tree_default', 'tree_fat', 'tree_detailed'];
const BUSHES = ['plant_bush', 'plant_bushDetailed', 'plant_bushSmall'];
const LOW = ['grass', 'grass_large', 'flower_yellowA', 'grass', 'flower_redA', 'grass_large', 'flower_purpleA'];
/** A number from a spot, the same every time, so a piece keeps its colour as the office is drawn again. */
const hash = (x: number, z: number) => Math.abs(Math.sin(x * 12.9898 + z * 78.233) * 43758.5453) % 1;

/** `room` with its grounds, `yard` set so the picture takes them in; nothing stands on `clear`, the roads running out through it, in metres. */
export function yardOf<R extends Room>(room: R, clear: { x: number; z: number; w: number; d: number }[] = []): R {
  const { blocks, put } = pen();
  const { w, d } = room;
  // The same office always gets the same grounds: a random walk seeded by its size.
  const rand = seeded(Math.round(w * 100) * 7919 + Math.round(d * 100));
  const placed: [number, number, number][] = [];
  /** A spot on the grounds clear of the building (by `gap`) and of what stands already (by each one's room); null after a few tries. */
  const spot = (gap: number, room: number, { front }: { front: boolean }): [number, number] | null => {
    for (let t = 0; t < 40; t++) {
      const [x, z] = [-REACH + rand() * (w + 2 * REACH), -REACH + rand() * (d + 2 * REACH)];
      const inside = x > -gap && x < w + gap && z > -gap && z < d + gap;
      // Nothing tall before the front wall, where it would stand over the room.
      const out = x < -REACH || x > w + REACH || z < -REACH || z > d + REACH;
      const onRoad = clear.some((c) => x > c.x && x < c.x + c.w && z > c.z && z < c.z + c.d);
      if (inside || out || onRoad || (!front && z > d - 0.5)) continue;
      if (placed.some(([px, pz, r]) => Math.hypot(px - x, pz - z) < r + room)) continue;
      placed.push([x, z, room]);
      return [x, z];
    }
    return null;
  };
  const area = (w + 2 * REACH) * (d + 2 * REACH) - w * d;
  for (let i = 0; i < area / 9; i++) {
    const at = spot(1.0, 0.9, { front: false });
    if (at) piece({ put, name: TREES[i % TREES.length], at, tall: TREE_H * (0.7 + 0.3 * rand()) });
  }
  for (let i = 0; i < area / 7; i++) {
    const at = spot(0.5, 0.45, { front: false });
    if (at) piece({ put, name: BUSHES[i % BUSHES.length], at, tall: 0.4 + 0.3 * rand() });
  }
  for (let i = 0; i < area / 1.6; i++) {
    const at = spot(0.25, 0.15, { front: true });
    if (at) piece({ put, name: LOW[i % LOW.length], at, tall: 0.2 + 0.2 * rand() });
  }
  return { ...room, yard: YARD, blocks: [...blocks, ...room.blocks] };
}

/** Numbers in [0, 1), the same run for the same seed (mulberry32). */
function seeded(seed: number) {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}
