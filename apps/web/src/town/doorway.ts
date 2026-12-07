// A city door opens into a real doorway: behind its leaves the building is hollowed as deep as a leaf is wide, with a floor and a dark
// back, so an opening leaf turns into that space and what shows past it is the space, not the wall it stood on.
import { THROUGH } from '#src/town/palette.ts';
import { DOOR, type Block } from '#src/town/room.ts';
import { leavesOf } from '#src/town/swing.ts';

type Box = { from: [number, number, number]; to: [number, number, number] };

/** `b` less what lies in `hole`: up to six blocks, each like `b`. A cylinder or a model is left whole. */
export function carve(b: Block, hole: Box): Block[] {
  const apart = [0, 1, 2].some((a) => b.to[a] <= hole.from[a] || b.from[a] >= hole.to[a]);
  if (apart || b.round || b.model) return [b];
  const out: Block[] = [];
  let [from, to] = [[...b.from], [...b.to]] as [Box['from'], Box['to']];
  for (const a of [0, 1, 2]) {
    if (from[a] < hole.from[a]) {
      out.push({ ...b, from: [...from], to: to.map((v, i) => (i === a ? hole.from[a] : v)) as Box['to'] });
      from = from.map((v, i) => (i === a ? hole.from[a] : v)) as Box['from'];
    }
    if (to[a] > hole.to[a]) {
      out.push({ ...b, from: from.map((v, i) => (i === a ? hole.to[a] : v)) as Box['from'], to: [...to] });
      to = to.map((v, i) => (i === a ? hole.to[a] : v)) as Box['to'];
    }
  }
  return out;
}

/** How much deeper the doorway is than its widest leaf, so a leaf opened short of a right angle clears its back. */
const CLEAR = 0.06;

/** `blocks` with a doorway behind each door tagged in `tags`, its floor at `floor` high: what stands in the way of its leaves (the
 *  building, a frame behind them) is cut back to the doorway's sides, all the way down, and the doorway gets a floor and a dark back.
 *  Pieces of one block stay one object, and the floor is solid, so nobody walks in. */
export function hollowed(blocks: Block[], tags: string[], floor: number): Block[] {
  let out = blocks;
  tags.forEach((tag, n) => {
    const leaves = leavesOf(out, tag, 'left');
    if (!leaves) return;
    const x0 = Math.min(...leaves.spans.map(([a]) => a));
    const x1 = Math.max(...leaves.spans.map(([, b]) => b));
    const back = leaves.z - Math.max(...leaves.spans.map(([a, b]) => b - a)) - CLEAR;
    const hole: Box = { from: [x0, 0, back], to: [x1, leaves.h, leaves.z] };
    // Clicked, the doorway is its building's.
    const house = `house:${tag.slice(DOOR.length + 1)}`;
    // The floor reaches the shut leaves' back, no farther out than the building stood.
    const sill = Math.min(...out.filter((b) => b.tag === tag).map((b) => b.from[2]));
    out = out.flatMap((b, k) => {
      // The ground (the pavement under it all) stays.
      if (b.tag === tag || b.to[1] <= floor) return [b];
      const pieces = carve(b, hole);
      return pieces.length === 1 && pieces[0] === b ? [b] : pieces.map((p) => ({ ...p, part: b.part ?? `cut:${n}:${k}` }));
    });
    out.push(
      { from: [x0, floor, back], to: [x1, floor + 0.005, sill], kind: 'floor', solid: true, tag: house },
      { from: [x0, floor, back], to: [x1, leaves.h, back + 0.01], kind: 'side', colour: THROUGH, tag: house },
    );
  });
  return out;
}
