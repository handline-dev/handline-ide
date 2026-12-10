// The office camera: tilted down by PITCH, yet every vertical edge stays a vertical pixel column. A point is drawn where the tilted camera
// sees its spot on the floor, then lifted straight up the screen by its height, foreshortened as the camera would and stretched by LIFT so
// furniture keeps its stature. The shaders (scene3d.ts) and `toPixel` here do the same sum.
import { Matrix4, PerspectiveCamera, Vector3 } from 'three';
import { SLAB, WALL_T, type Room } from '#src/town/room.ts';

/** How steeply the office camera looks down, in radians; while an office is arranged it looks nearly straight down (EDIT_PITCH). */
export const PITCH = (57 * Math.PI) / 180;
export const EDIT_PITCH = (80 * Math.PI) / 180;
const LIFT = 1.5;
const DISTANCE = 24; // metres from the room's middle: far enough that the perspective stays gentle
/** How tall the room's measure of a person stands, in picture pixels: so that an agent's figure (poses.ts FIGURE_TALL), drawn a picture
 *  pixel to a pixel of its sheet, stands as tall beside the furniture as a person would. */
export const PERSON_PX = 59;
/** How tall a person of median height stands on screen at the default zoom, in an office and in the city, in layout pixels. */
export const NEAR_PX = 70;
const PERSON_M = 0.86;
const MARGIN = 3;
/** How high the trees on an office's grounds reach (yard.ts). */
export const TREE_H = 2.6;

export type View = {
  camera: PerspectiveCamera;
  /** Camera-space up per world metre of height, the shaders' lift. */
  lift: number;
  w: number;
  h: number;
  /** Picture pixels per unit of the camera's own projection: another view keeping it keeps the floor's size in the picture. */
  s: number;
  toPixel: (x: number, y: number, z: number) => [number, number];
  /** How far a point on the floor at picture row y moves across the picture, in pixels, for each metre the camera moves right: a + b y.
   *  The middle depth stays put; a row nearer moves one way, a row farther the other, and a point above the floor moves as its row's
   *  floor, near enough for a camera within a metre of where the picture was drawn from. */
  side: [number, number];
  /** Picture pixel x of a point at the room's middle depth, `a + b x`: the same wherever the camera stands across (aim.ts). */
  middle: [number, number];
};

/** The camera on a room and the picture's size: whole pixels, the room and its walls inside with a small margin. A person stands
 *  `personPx` tall, unless `s` keeps the floor as big as another view of it has it. */
export function viewOf(
  room: Pick<Room, 'w' | 'd' | 'wallH' | 'eye' | 'eyes' | 'pitch' | 'distance' | 'personPx' | 'yard'>,
  keep: { s?: number } = {},
): View {
  const centre = new Vector3(room.eye ?? room.w / 2, 0, room.d / 2);
  const pitch = room.pitch ?? PITCH;
  const eye = centre.clone().add(new Vector3(0, Math.sin(pitch), Math.cos(pitch)).multiplyScalar(room.distance ?? DISTANCE));
  const camera = new PerspectiveCamera();
  camera.position.copy(eye);
  camera.lookAt(centre);
  camera.updateMatrixWorld();
  const view = camera.matrixWorldInverse;
  const up = new Vector3(0, 1, 0).transformDirection(camera.matrixWorld).y; // the camera's up axis, in world y
  const lift = up * LIFT;
  /** Where a point lands before scaling: x and y over the depth of its floor spot. */
  const raw = (x: number, y: number, z: number): [number, number] => {
    const g = new Vector3(x, 0, z).applyMatrix4(view);
    return [g.x / -g.z, (g.y + y * lift) / -g.z];
  };
  const [, foot] = raw(centre.x, 0, centre.z);
  const [, head] = raw(centre.x, PERSON_M, centre.z);
  const s = keep.s ?? (room.personPx ?? PERSON_PX) / (head - foot);
  const [t, H] = [WALL_T, room.wallH];
  // Across the camera's whole range (`eyes`) too: the picture keeps one size and its middle stays put wherever the camera stands.
  const mid = -new Vector3(centre.x, 0, centre.z).applyMatrix4(view).z;
  const from =
    (e: number) =>
    (x: number, y: number, z: number): [number, number] => {
      const [rx, ry] = raw(x + centre.x - e, y, z);
      return [rx + (e - centre.x) / mid, ry];
    };
  // With grounds round it (yard.ts), their edge: the trees' tops behind, the ground in front.
  const yard = room.yard ?? 0;
  const corners = (room.eyes ?? [centre.x]).flatMap((e) =>
    [-t - yard, room.w + t + yard].flatMap((x) =>
      [
        [yard ? Math.max(H, TREE_H) : H, -t - yard],
        [H, room.d],
        [-SLAB, room.d + yard],
      ].map(([y, z]) => from(e)(x, y, z)),
    ),
  );
  const xs = corners.map((c) => c[0]);
  const ys = corners.map((c) => c[1]);
  const w = Math.ceil((Math.max(...xs) - Math.min(...xs)) * s) + 2 * MARGIN;
  const h = Math.ceil((Math.max(...ys) - Math.min(...ys)) * s) + 2 * MARGIN;
  const ox = MARGIN - Math.min(...xs) * s;
  const oy = MARGIN + Math.max(...ys) * s;
  // The projection that puts raw (x, y) at pixel (s x + ox, oy - s y); the shaders hand it the floor spot's x and y scaled to the
  // point's own depth, so the depth test still sees the true depth.
  const [n, f] = [1, (room.distance ?? DISTANCE) + Math.max(room.w, room.d) + 20];
  // prettier-ignore
  camera.projectionMatrix = new Matrix4().set(
    (2 * s) / w, 0, 1 - (2 * ox) / w, 0,
    0, (2 * s) / h, (2 * oy) / h - 1, 0,
    0, 0, -(f + n) / (f - n), (-2 * f * n) / (f - n),
    0, 0, -1, 0,
  );
  camera.projectionMatrixInverse.copy(camera.projectionMatrix).invert();
  const toPixel = (x: number, y: number, z: number): [number, number] => {
    const [rx, ry] = raw(x, y, z);
    return [s * rx + ox, oy - s * ry];
  };
  const a0 = toPixel(0, 0, room.d / 2)[0];
  const middle: [number, number] = [a0, toPixel(1, 0, room.d / 2)[0] - a0];
  // A row moves as the camera would see it, less the middle depth's move, which the picture's frame takes back.
  const across = (z: number) => middle[1] - s / -new Vector3(centre.x, 0, z).applyMatrix4(view).z;
  const [y0, y1] = [toPixel(centre.x, 0, 0)[1], toPixel(centre.x, 0, room.d)[1]];
  const b = (across(room.d) - across(0)) / (y1 - y0);
  return { camera, lift, w, h, s, toPixel, side: [across(0) - b * y0, b], middle };
}

/** The vertex shader's ending that does the same sum as `toPixel`; it needs `transformed` and a `uLift` uniform. */
export const PROJECT_GLSL = /* glsl */ `
  vec4 tWorld = modelMatrix * vec4(transformed, 1.0);
  vec4 tFloor = viewMatrix * vec4(tWorld.x, 0.0, tWorld.z, 1.0);
  vec4 tTrue = viewMatrix * tWorld;
  float tK = tTrue.z / tFloor.z;
  vec4 mvPosition = vec4(tFloor.x * tK, (tFloor.y + tWorld.y * uLift) * tK, tTrue.z, 1.0);
  gl_Position = projectionMatrix * mvPosition;
`;

/** The camera on `frame` across from `eye`, looking down `pitch` (the room's own when null) with the floor kept as big as there. */
export function viewAt(frame: Parameters<typeof viewOf>[0], eye: number, pitch: number | null): View {
  const own = viewOf({ ...frame, eye });
  return pitch === null ? own : viewOf({ ...frame, eye, pitch }, { s: own.s });
}

/** The biggest picture `frame` takes at any pitch on the way from the room's own to EDIT_PITCH: a picture between the two can be
 *  bigger than either. */
export function largestTilted(frame: Parameters<typeof viewOf>[0]): { w: number; h: number } {
  const from = frame.pitch ?? PITCH;
  let [w, h] = [0, 0];
  for (let i = 0; i <= 16; i++) {
    const v = viewAt(frame, frame.eye ?? frame.w / 2, from + ((EDIT_PITCH - from) * i) / 16);
    [w, h] = [Math.max(w, v.w), Math.max(h, v.h)];
  }
  // A few pixels over, for a pitch between two of those looked at.
  return { w: w + 8, h: h + 8 };
}
