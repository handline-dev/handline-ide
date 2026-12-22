import * as THREE from 'three';
import { describe, expect, it } from 'vitest';
import { coffeeTable } from '#src/town/furniture.ts';
import { mirrored } from '#src/town/layout.ts';
import { lightOn, lightsOf, MAX_LIGHTS, NIGHT_IN, PACKED, type Light } from '#src/town/nightLight.ts';
import { drawPiece } from '#src/town/pieces.ts';
import { pen, WALLS, type Block, type Room } from '#src/town/room.ts';
import { geometryOf, sceneOf } from '#src/town/scene3d.ts';

type At = [number, number, number];
const lamp = (at: At, more: Partial<Light> = {}): Block => ({
  from: at,
  to: at,
  kind: 'lit',
  light: { colour: [255, 255, 255], reach: 2, ...more },
});
const wall = (from: At, to: At): Block => ({ from, to, kind: 'wall' });
/** A wall along z, as a room draws it. */
const sideWall = (from: At, to: At): Block => ({ from, to, kind: 'side', part: WALLS });
/** The red a person at `at` keeps in the light of `blocks`; the dark's own is NIGHT_IN[0]. */
const redAt = (blocks: Block[], at: At) => lightOn(lightsOf(blocks).packed, at)[0];
const dark = NIGHT_IN[0];
/** Where the one light of `blocks` is on the floor. */
const spotOf = (blocks: Block[]) => {
  const { packed } = lightsOf(blocks);
  return [packed[0], packed[2]].map((v) => Number(v.toFixed(3)));
};

describe('the lights after dark', () => {
  it('lights who is near, brighter the nearer, and leaves the rest in the dark', () => {
    const [near, far, out] = [0.3, 1.2, 2.5].map((x) => redAt([lamp([0, 1, 0])], [x, 1, 0]));
    expect(near).toBeGreaterThan(far);
    expect(far).toBeGreaterThan(dark);
    expect(out).toBe(dark);
  });

  it('lights a face turned away from it less, never none', () => {
    const packed = lightsOf([lamp([0, 0.45, 0])]).packed;
    const [toward, away] = [-0.4, 0.4].map((z) => lightOn(packed, [0, 0.45, z], [0, 0, 1])[0]);
    expect(away).toBeLessThan(toward);
    expect(away).toBeGreaterThan(dark);
  });

  it("small, lights only a face turned toward it: a sitter shades their chair's back from their screen", () => {
    const packed = lightsOf([lamp([0, 0.45, 0], { reach: 0.75 })]).packed;
    const [toward, away] = [-0.3, 0.3].map((z) => lightOn(packed, [0, 0.45, z], [0, 0, 1])[0]);
    expect(toward).toBeGreaterThan(dark);
    expect(away).toBe(dark);
  });

  it('goes through no wall, along x or z', () => {
    const blocks = [lamp([0, 1, 0]), sideWall([0.5, 0, -1], [0.6, 1, 1]), wall([-1, 0, 0.5], [1, 1, 0.6])];
    expect(redAt(blocks, [0.8, 1, 0])).toBe(dark);
    expect(redAt(blocks, [0, 1, 0.8])).toBe(dark);
    expect(redAt(blocks, [-0.8, 1, 0])).toBeGreaterThan(dark);
  });

  it('lights nothing under the top it stands on', () => {
    const blocks = [lamp([0, 0.5, 0], { on: 0.4 })];
    expect(redAt(blocks, [0.1, 0.45, 0])).toBeGreaterThan(dark);
    expect(redAt(blocks, [0.1, 0.3, 0])).toBe(dark);
  });

  it('goes where its piece is moved and where a mirrored room has it', () => {
    const at = (shift?: [number, number]) => {
      const { blocks, put } = pen();
      drawPiece(put, { kind: 'coffeeTable', args: { x: 1, z: 1 }, shift }, 0.5);
      return blocks;
    };
    const { blocks, put } = pen();
    coffeeTable({ put, x: 1, z: 1 });
    const [x, z] = spotOf(blocks);
    expect(spotOf(at([2, 1]))).toEqual([x + 1, z + 0.5]);
    const room: Room = { w: 6, d: 4, wallH: 1, people: [], blocks, places: [], entry: [0, 0] };
    expect(spotOf(mirrored(room).blocks)).toEqual([6 - x, z]);
  });

  it('says whose work each beats with', () => {
    expect(lightsOf([lamp([0, 1, 0]), lamp([5, 1, 0], { beat: 'studio.api' })]).beats).toEqual([undefined, 'studio.api']);
  });

  it('beats only on the room: the people keep a steady light', () => {
    const room = { w: 6, d: 4, blocks: [lamp([0.2, 1, 0.2]), lamp([3, 1, 2], { beat: 'studio.api' })] };
    const built = sceneOf(geometryOf(room), 0);
    const steady = built.lights.slice();
    const mesh = built.scene.children.find((c): c is THREE.Mesh => c instanceof THREE.Mesh);
    const roomLights = () => (mesh?.material as THREE.ShaderMaterial).uniforms.uLights.value.map((v: THREE.Vector4) => v.toArray()).flat();
    const before = roomLights();
    built.beat(() => 1.5);
    expect(built.lights).toEqual(steady);
    expect(roomLights()).not.toEqual(before);
    built.dispose();
  });

  it('draws the strongest when there are more than the shader has room for', () => {
    const many = Array.from({ length: MAX_LIGHTS + 5 }, (_, i) => lamp([i * 5, 1, 0]));
    const { packed, pieces } = lightsOf([...many, lamp([-5, 1, 0], { power: 2 })]);
    expect([packed.length, pieces.length]).toEqual([MAX_LIGHTS * PACKED, MAX_LIGHTS]);
    expect(packed[0]).toBe(-5);
  });
});

describe('a room with no blocks', () => {
  it('has an empty geometry', () => {
    expect(geometryOf({ blocks: [], w: 4, d: 4 }).attributes).toEqual({});
  });
});
