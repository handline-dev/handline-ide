import { afterEach, describe, expect, it, vi } from 'vitest';
import type { AgentView, Office } from '@handline/client';
import { paceFrames, requestFrame } from '#src/town/frames.ts';
import { arrangedOf, frameOf, heardOf, houseOf, personAt, wholeOf, type Scene } from '#src/town/phoneScene.ts';
import { planWide } from '#src/town/planWide.ts';
import { signsOf } from '#src/town/groupSigns.ts';
import { MY_DESK } from '#src/town/room.ts';
import type { Figure } from '#src/town/people.ts';

const agent = (key: string, workspace: string) => ({ key, name: key, workspace, state: 'idle' }) as unknown as AgentView;
const scene = (over: Partial<Scene> = {}): Scene => ({ workspace: 'w1', me: 'me', office: null, agents: [], people: [], ...over });

describe('what the phone page hears from its host', () => {
  it('takes a scene or a visible message, as text or parsed', () => {
    const s = scene({ agents: [agent('a1', 'w1')] });
    expect(heardOf(JSON.stringify({ type: 'scene', scene: s }))).toEqual({ type: 'scene', scene: s });
    expect(heardOf({ type: 'visible', visible: false })).toEqual({ type: 'visible', visible: false });
  });

  it('draws the room of each team as the listed workspace has them', () => {
    const listed = { key: 'w1', name: 'one', lead: null, groups: [{ id: 1, name: 'Core' }] } as unknown as Scene['listed'];
    const heard = heardOf({ type: 'scene', scene: scene({ listed }) });
    expect(heard?.type === 'scene' && houseOf(heard.scene).groups).toEqual([{ id: 1, name: 'Core' }]);
  });

  it('fills what the host left out and refuses what it cannot draw', () => {
    expect(heardOf({ type: 'scene', scene: { workspace: 'w1', me: 'me', office: null, agents: [] } })).toEqual({
      type: 'scene',
      scene: scene(),
    });
    for (const bad of ['{', '1', null, [], { type: 'other' }, { type: 'visible', visible: 'no' }, { type: 'scene' }]) {
      expect(heardOf(bad)).toBeNull();
    }
    expect(heardOf({ type: 'scene', scene: { workspace: 1, me: 'me', office: null, agents: [] } })).toBeNull();
    expect(heardOf({ type: 'scene', scene: { workspace: 'w1', me: 'me', office: 5, agents: [] } })).toBeNull();
  });
});

describe('the office from a scene', () => {
  it('seats the workspace’s agents and no others', () => {
    const house = houseOf(scene({ agents: [agent('a1', 'w1'), agent('a2', 'w2')] }));
    expect(house.key).toBe('w1');
    expect(house.people.map((p) => p.key)).toEqual(['a1']);
  });

  it('sits a resting agent at its desk while a temp lent from it is at work, as the app’s Town does', () => {
    const temp = { ...agent('a1-temp', 'w1'), hired_from: 'a1', state: 'running', task: { id: 'T1', title: 't' } } as unknown as AgentView;
    const house = houseOf(scene({ agents: [agent('a1', 'w1'), temp] }));
    expect(house.people.map((p) => p.key)).toEqual(['a1']);
    expect(house.people[0].activity).toBe('working');
  });

  it('waits for the office to be read, then draws the layout the daemon keeps, or the town’s own when nobody arranged it', () => {
    const layout = { v: 1 } as unknown as NonNullable<Office['layout']>;
    expect(arrangedOf(null)).toBeUndefined();
    expect(arrangedOf({ version: 3, arranged: false, layout } as Office)).toBeNull();
    expect(arrangedOf({ version: 3, arranged: true, layout } as Office)).toEqual({ version: 3, layout });
    expect(arrangedOf({ version: 3, arranged: true, layout: null } as Office)).toBeNull();
  });
});

describe('a sample office', () => {
  const sample = { lead: 'a1', talks: 'you', gives: null };
  const sampled = scene({ agents: ['a1', 'a2', 'a3'].map((k) => agent(k, 'w1')), sample });

  it('is heard with its sample, and drawn as any other without a lead', () => {
    expect(heardOf({ type: 'scene', scene: sampled })).toEqual({ type: 'scene', scene: sampled });
    expect(heardOf({ type: 'scene', scene: { ...sampled, sample: {} } })).toEqual({
      type: 'scene',
      scene: scene({ agents: sampled.agents }),
    });
  });

  it('seats the lead at the desk beside the founder’s, and no room has a sign', () => {
    const house = houseOf(sampled);
    const room = planWide({ house });
    const desk = (tag: string) => room.blocks.find((b) => b.tag === tag && (tag === MY_DESK || b.part?.startsWith('desk:')))!;
    expect(desk('desk:a1').from[2]).toBeCloseTo(desk(MY_DESK).from[2]);
    expect(desk('desk:a2').from[2]).not.toBeCloseTo(desk(MY_DESK).from[2]);
    expect(room.signs).toBeUndefined();
    expect(signsOf(room, house)).toEqual([]);
  });
});

describe('a tap on the picture', () => {
  const fig = (key: string, z: number, x: number): Figure => ({ person: { key }, z, box: { x, y: 10, w: 20, h: 30 } }) as unknown as Figure;
  const ground = { toPixel: () => [0, 0] as [number, number], sprite: 1 };
  const at = (p: [number, number], movers = new Map()) =>
    personAt({ figures: [fig('far', 1, 0), fig('near', 2, 10)], movers, ground, at: p });

  it('names the person under it, the nearer where two overlap, and none on the floor', () => {
    expect(at([2, 20])).toBe('far');
    expect(at([15, 20])).toBe('near');
    expect(at([200, 200])).toBeNull();
  });

  it('is a finger wide: a little off the figure still counts', () => {
    expect(at([-4, 20])).toBe('far');
    expect(at([-8, 20])).toBeNull();
  });

  it('skips a seated figure that is up and walking', () => {
    const movers = new Map([['near', { at: [0, 0] }]]);
    expect(personAt({ figures: [fig('near', 2, 10)], movers: movers as never, ground, at: [15, 20] })).toBeNull();
  });
});

describe('the camera on the room', () => {
  const shape = { top: 0, bottom: 400, side: () => [0, 600] } as unknown as Parameters<typeof frameOf>[0];

  it('holds a room wider than the view by its top left corner', () => {
    expect(frameOf(shape, [300, 300], { scale: 1 })).toEqual([150 - 10, 150 - 10]);
  });

  it('holds a pixel asked for as near as the walls let it be', () => {
    expect(frameOf(shape, [300, 300], { scale: 1, focus: [300, 200] })).toEqual([300, 200]);
    expect(frameOf(shape, [300, 300], { scale: 1, focus: [0, 0] })).toEqual([140, 140]);
    expect(frameOf(shape, [300, 300], { scale: 1, focus: [900, 900] })).toEqual([460, 260]);
  });

  it('centres a room that fits along an axis', () => {
    expect(frameOf(shape, [800, 300], { scale: 1 })).toEqual([300, 140]);
  });

  it('fits the whole room, its walls clear of the edges, along the tighter axis', () => {
    expect(wholeOf(shape, [310, 420], 1)).toBeCloseTo(0.5);
    expect(wholeOf(shape, [620, 210], 0.5)).toBeCloseTo(1);
  });
});

describe('the pace of the frames', () => {
  afterEach(() => {
    paceFrames({});
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it('holds frames to a pace, and none while paused, keeping the steps for when they go on', () => {
    vi.useFakeTimers();
    const frames: FrameRequestCallback[] = [];
    vi.stubGlobal('requestAnimationFrame', (f: FrameRequestCallback) => frames.push(f));
    const seen: string[] = [];
    paceFrames({ fps: 10, paused: true });
    requestFrame(() => seen.push('a'));
    vi.advanceTimersByTime(1000);
    expect(frames).toHaveLength(0);
    paceFrames({ fps: 10, paused: false });
    expect(frames).toHaveLength(1);
    frames.shift()!(performance.now());
    expect(seen).toEqual(['a']);
    requestFrame(() => seen.push('b'));
    expect(frames).toHaveLength(0);
    vi.advanceTimersByTime(100);
    expect(frames).toHaveLength(1);
    frames.shift()!(performance.now());
    expect(seen).toEqual(['a', 'b']);
  });
});
