// Where an office's room is in its picture, worked out the same on the page and in the office's worker (officeWork.ts).
import { highestOf, shapeOf } from '#src/town/cityPicture.ts';
import type { Box } from '#src/town/people.ts';
import { SLAB, WALL_T, type Room } from '#src/town/room.ts';
import type { Seen } from '#src/town/scene3d.ts';
import type { Shape } from '#src/town/zoom.ts';

/** Whether a box on the picture reaches into the front wall: below the wall's top (`top`, per pixel column) in any of its columns. */
export function touches(top: Int32Array, box: Box): boolean {
  const bottom = box.y + box.h;
  for (let x = Math.max(0, Math.floor(box.x)); x < Math.min(top.length, Math.ceil(box.x + box.w)); x++) if (top[x] < bottom) return true;
  return false;
}

/** Whether a block stands on the room and its walls, not on the grounds round it. */
export const within =
  (room: Pick<Room, 'w' | 'd'>) =>
  (b: Room['blocks'][number]): boolean =>
    b.from[0] >= -WALL_T && b.to[0] <= room.w + WALL_T && b.from[2] >= -WALL_T && b.to[2] <= room.d + WALL_T;

/** What of the picture `room` takes: its side walls' outer faces, from the top of what stands highest on it (`highest`, picture rows) to
 *  the front of its slab, the grounds round it left out. */
export function roomShape(toPixel: Seen['toPixel'], room: Pick<Room, 'w' | 'd'>, highest: number): Shape {
  const walls = (x: number, y: number, z: number) => toPixel(x - WALL_T, y, z);
  const shape = shapeOf({ toPixel: walls, w: room.w + 2 * WALL_T, d: room.d, highest });
  return { ...shape, bottom: toPixel(room.w / 2, -SLAB, room.d)[1] };
}

/** The top of what stands highest on `room` in the picture. */
export function highestOn(toPixel: Seen['toPixel'], room: Pick<Room, 'w' | 'd' | 'blocks'>): number {
  const on = room.blocks.filter(within(room));
  return highestOf(toPixel, on);
}
