// What the founder walks on in a drawn room, an office or the city: the room's footprints as a walk grid, and the camera's sums both ways.
import { Vector3 } from 'three';
import type { Ground } from '#src/town/founder.tsx';
import { DOOR, WALLS, type Room } from '#src/town/room.ts';
import type { Seen } from '#src/town/scene3d.ts';
import type { Picture } from '#src/town/shade.ts';
import { floorOf, nearestTile, type Floor, type Grid, type Rect, type Spot } from '#src/town/walk.ts';
import { FLAT, SCALE } from '#src/town/people.ts';
import { PERSON_PX } from '#src/town/view.ts';

/** `speed` in metres a second and `stride` between the two feet frames; `grid` the walk grid's step and margins (an office's when left out);
 *  `floor`, when already made, the walk grid itself. */
export function groundOf(
  pic: Picture,
  frame: Seen,
  room: Room,
  walk: { speed: number; stride: number; grid?: Grid; tile?: number; floor?: Floor },
): Ground {
  const camera = frame.camera;
  const toCamera = camera.matrixWorldInverse;
  // On the floor the picture is the camera's own projection, so a pixel's ray meets the floor where that pixel shows it.
  const toFloor = (px: number, py: number): Spot => {
    const p = new Vector3((px / frame.w) * 2 - 1, 1 - (py / frame.h) * 2, 0.5).unproject(camera).sub(camera.position);
    const t = -camera.position.y / p.y;
    return [camera.position.x + t * p.x, camera.position.z + t * p.z];
  };
  return {
    pic,
    // A door swings away from the picture's pixels of it (door.tsx), so those never cover the founder walking through it.
    under: frame.meta.map((m) => FLAT.has(m.kind) || m.tag?.split(':')[0] === DOOR),
    tags: frame.meta.map((m) => m.tag),
    walls: frame.meta.map((m) => m.part === WALLS),
    floor: walk.floor ?? floorOf(room.w, room.d, frame.solid, walk.grid),
    entry: room.entry,
    speed: walk.speed,
    stride: walk.stride,
    tile: walk.tile,
    toPixel: frame.toPixel,
    toFloor,
    depthOf: (x, y, z) => -new Vector3(x, y, z).applyMatrix4(toCamera).z,
    sprite: (SCALE * (room.personPx ?? PERSON_PX)) / PERSON_PX,
  };
}

/** How far round a standing person the founder keeps, in metres: with the body's margin, its square is not free floor. */
const PERSON_R = 0.1;

/** `room` with whoever stands (starting, or in the HQ) on a free square's middle of its own, and each such person solid, so the founder
 *  walks round them as round furniture. */
export function onSquares(room: Room, solid: readonly Rect[], tile: number): { room: Room; solid: Rect[] } {
  const floor = floorOf(room.w, room.d, solid);
  const people: Rect[] = [];
  const places = room.places.map((p) => {
    if (p.how !== 'door') return p;
    const at = nearestTile(floor, tile, [p.x, p.z]);
    if (!at) return p;
    // Taken: the next one stands on another square.
    floor.free[Math.floor(at[1] / floor.cell) * floor.cols + Math.floor(at[0] / floor.cell)] = 0;
    people.push({ x0: at[0] - PERSON_R, z0: at[1] - PERSON_R, x1: at[0] + PERSON_R, z1: at[1] + PERSON_R });
    return { ...p, x: at[0], z: at[1] };
  });
  return { room: { ...room, places }, solid: [...solid, ...people] };
}
