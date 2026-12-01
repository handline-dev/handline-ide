// A door's leaves turned about their hinges in 3D by the room's own shaders (scene3d.ts), so a swinging door is the room drawn again, not
// its picture's pixels moved. Each vertex of a door's blocks carries its door's number and its leaf's hinge; one uniform says which door
// swings and how far.
import type { Block } from '#src/town/room.ts';

/** A door in the room, in metres: its face at z, its height, and each leaf's span along x (two part from the middle, hinged at both
 *  ends; one hinges at its `hinge` end). */
export type Leaves = { z: number; h: number; spans: [number, number][]; hinge: 'left' | 'right' };
/** A door that swings: the tag on its blocks, and its leaves. */
export type Hinged = { tag: string; leaves: Leaves };

/** A door's leaves from the room's blocks with its tag: those standing on the floor (a pane set in a leaf does not, nor a leaf's frame). */
export function leavesOf(blocks: Block[], tag: string, hinge: Leaves['hinge']): Leaves | null {
  const on = blocks.filter((b) => b.tag === tag && b.from[1] === 0 && b.kind !== 'frame').sort((a, b) => a.from[0] - b.from[0]);
  if (on.length === 0) return null;
  return { z: on[0].to[2], h: on[0].to[1], spans: on.map((b) => [b.from[0], b.to[0]]), hinge };
}

/** Per block: its door's number (from 1; 0 none), and its leaf's hinge x and z and which way along x the leaf runs from it (+1 or -1). A
 *  block turns with the leaf whose span holds its middle, a pane with the leaf it is set in. */
export function hingesOf(blocks: Block[], doors: Hinged[]): { door: number; hinge: [number, number, number] }[] {
  const number = new Map(doors.map((d, i) => [d.tag, i]));
  return blocks.map((b) => {
    const i = b.tag === undefined ? undefined : number.get(b.tag);
    if (i === undefined) return { door: 0, hinge: [0, 0, 0] };
    const { leaves } = doors[i];
    const mid = (b.from[0] + b.to[0]) / 2;
    const k = Math.max(0, leaves.spans.filter(([x0]) => x0 <= mid).length - 1);
    const [x0, x1] = leaves.spans[k];
    // A pair hinges at its outer ends.
    const right = leaves.spans.length > 1 ? k > 0 : leaves.hinge === 'right';
    return { door: i + 1, hinge: right ? [x1, leaves.z, -1] : [x0, leaves.z, 1] };
  });
}

/** Vertex shader declarations: `swingOf()` is this vertex's turn in radians, `swung` turns a point or (`w` 0) a direction by it. */
export const SWING_GLSL = /* glsl */ `
  uniform vec3 uSwing;
  varying float vSwung;
  attribute float aDoor;
  attribute vec3 aHinge;
  float swingOf() { return aDoor > 0.5 && abs(aDoor - uSwing.x) < 0.5 ? -uSwing.z * aHinge.z * uSwing.y : 0.0; }
  vec3 swung(vec3 p, float a, float w) {
    vec2 d = p.xz - aHinge.xy * w;
    vec2 t = vec2(d.x * cos(a) + d.y * sin(a), -d.x * sin(a) + d.y * cos(a));
    return vec3(t.x + aHinge.x * w, p.y, t.y + aHinge.y * w);
  }`;

/** How much nearer a turned leaf is drawn, in metres: more than it can sink behind the frame round it, less than the camera stands off. */
const PULL = 2;

/** After PROJECT_GLSL (view.ts), with `tSwing` the vertex's turn: a turned leaf is drawn over whatever it turns into or past, as a door
 *  seen through its doorway is (SWUNG_GLSL keeps it to the doorway); `tShut` is where the vertex stands shut. */
export const SHUT_DEPTH_GLSL = /* glsl */ `
  vec4 tShut = viewMatrix * modelMatrix * vec4(position, 1.0);
  vSwung = tSwing != 0.0 ? 1.0 : 0.0;
  // Drawn as if PULL metres nearer: in front of what stands round its doorway, its own faces still in order.
  if (tSwing != 0.0) {
    vec4 tNear = projectionMatrix * vec4(mvPosition.xy, mvPosition.z + ${PULL.toFixed(1)}, 1.0);
    gl_Position.z = tNear.z / tNear.w * gl_Position.w;
  }`;

/** Fragment shader: a turned leaf is drawn only in `uDoorway`, the doorway in GL pixels (x0 y0 x1 y1) and, for a leaf swung toward the
 *  viewer, below it. Call `swungOut()` first in main. */
export const SWUNG_GLSL = /* glsl */ `
  uniform vec4 uDoorway;
  varying float vSwung;
  void swungOut() {
    vec2 p = gl_FragCoord.xy;
    if (vSwung > 0.5 && (p.x < uDoorway.x || p.y < uDoorway.y || p.x >= uDoorway.z || p.y >= uDoorway.w)) discard;
  }`;

/** How far a leaf opens, in radians: short of a right angle, which the camera would see edge-on. */
export const OPEN = (72 * Math.PI) / 180;
/** How much darker a leaf is turned fully from the light. */
export const DIM = 0.25;
