// What the phone's Town page is told and tells (PhoneOffice.tsx draws it): one office, look only. The host sends the daemon's own reads
// whole, so the page maps them as the app does and nothing is mapped twice; the page answers a tap on a person with that person's key.
import type { AgentView, Office as KeptOffice, Person as BoardPerson, Workspace } from '@handline/client';
import { townOf, type House } from '#src/town/model.ts';
import type { Box, Figure } from '#src/town/people.ts';
import type { Input } from '#src/town/officeWork.ts';
import type { Movers } from '#src/town/crowd.ts';
import { boxOn } from '#src/town/walking.tsx';
import { STANDING } from '#src/town/poses.ts';
import type { Ground } from '#src/town/founder.tsx';
import { roomBox } from '#src/town/pan.ts';
import type { Pair, Shape } from '#src/town/zoom.ts';

/** The daemon's reads for one workspace: its `office` (null until read), the `agents` of it and the board's `people`, `me` the viewer. */
export type Scene = {
  workspace: string;
  me: string;
  /** The workspace as listed, which holds its lead and its groups; a made-up office has none. */
  listed?: Workspace;
  office: KeptOffice | null;
  agents: AgentView[];
  people: BoardPerson[];
  /** The pictures on the office's easels the host has read, as data urls by attachment id. */
  pictures?: Record<string, string>;
  sample?: Sample;
};

/** An office made up to be watched: the whole of it in view, the founder at their desk and `lead` (an agent's key) at the one beside it, the
 *  others in one room. `talks`: who speaks now, an agent's key or YOU; `gives`: the paper one carries to a desk now, walked once for each `n`. */
export type Sample = { lead: string; talks: string | null; gives: { n: number; from: string; to: string } | null };
/** The founder, where a sample names who speaks. */
export const YOU = 'you';

/** What the host says to the page. `visible` false: nothing is drawn till it says true. */
export type ToPage = { type: 'scene'; scene: Scene } | { type: 'visible'; visible: boolean };
/** What the page says to the host. */
export type ToHost = { type: 'ready' } | { type: 'agent'; agent: string };

const isObject = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);

/** The host's message `raw` (its JSON text, or the value parsed), or null when it is not one the page knows. */
export function heardOf(raw: unknown): ToPage | null {
  let msg: unknown = raw;
  if (typeof raw === 'string') {
    try {
      msg = JSON.parse(raw);
    } catch {
      return null;
    }
  }
  if (!isObject(msg)) return null;
  if (msg.type === 'visible') return typeof msg.visible === 'boolean' ? { type: 'visible', visible: msg.visible } : null;
  if (msg.type !== 'scene' || !isObject(msg.scene)) return null;
  const { workspace, me, listed, office, agents, people, pictures, sample } = msg.scene;
  if (typeof workspace !== 'string' || typeof me !== 'string' || !Array.isArray(agents)) return null;
  if (office !== null && !isObject(office)) return null;
  return {
    type: 'scene',
    scene: {
      workspace,
      me,
      ...(isObject(listed) ? { listed: listed as unknown as Workspace } : {}),
      office: office as KeptOffice | null,
      agents: agents.filter(isObject) as unknown as AgentView[],
      people: (Array.isArray(people) ? people.filter(isObject) : []) as unknown as BoardPerson[],
      ...(isObject(pictures) ? { pictures: pictures as Record<string, string> } : {}),
      ...(isObject(sample) && typeof sample.lead === 'string' ? { sample: sample as Sample } : {}),
    },
  };
}

/** The workspace's house as the town has it: its agents, as many as are read, the temps lent from them beside them as the app's Town has
 *  them (a resting agent with a temp at work sits at its desk); none of the founder's turn, which the page does not show. */
export function houseOf({ workspace, listed, agents, sample }: Scene, now = Date.now()): House {
  // A lead in no team, the others in one, sits beside the founder (planWide.ts); that team has no name, so its room has no sign.
  const team = { id: 1, name: '' };
  const row = listed ?? ({ key: workspace, name: workspace, lead: sample?.lead ?? null, groups: sample && [team] } as unknown as Workspace);
  const own = agents.filter((a) => a.workspace === workspace);
  const mine = sample ? own.map((a) => (a.key === sample.lead ? a : { ...a, group: team.id })) : own;
  return townOf({ workspaces: [row], agents: mine.filter((a) => !a.hired_from), seats: mine, turn: [], counts: {}, now }).houses[0];
}

/** The layout the daemon keeps for what the office is drawn from: undefined until it is read (nothing is drawn fitted first), null when
 *  nobody arranged it. */
export function arrangedOf(office: KeptOffice | null): Input['arranged'] | undefined {
  if (!office) return undefined;
  return office.arranged && office.layout ? { version: office.version, layout: office.layout } : null;
}

/** How far a tap may fall off a figure and still be on it, in picture pixels: a finger is wider than a pen. */
const REACH = 6;

const hit = ({ x, y, w, h }: Box, [px, py]: [number, number]) =>
  px >= x - REACH && px <= x + w + REACH && py >= y - REACH && py <= y + h + REACH;

/** The person the tap at picture pixel `at` is on: the nearest in front (the largest floor row) of those seated and those walking. */
export function personAt({
  figures,
  movers,
  ground,
  at,
}: {
  figures: readonly Figure[];
  movers: Movers;
  ground: Pick<Ground, 'toPixel' | 'sprite'>;
  at: [number, number];
}): string | null {
  const found = [
    ...figures.filter((f) => !movers.has(f.person.key) && hit(f.box, at)).map((f) => ({ key: f.person.key, z: f.z })),
    ...[...movers].filter(([, m]) => hit(boxOn(ground, STANDING.sheet, m.at), at)).map(([key, m]) => ({ key, z: m.at[1] })),
  ];
  return found.sort((a, b) => b.z - a.z)[0]?.key ?? null;
}

/** How near the office is held, as a share of its size in the app: half, where a person is still a person and a name still reads. */
export const PHONE_ZOOM = 0.5;
/** Picture pixels kept between the room's left and top walls and the view's edge. */
const EDGE = 10;

/** The picture pixel to hold in the middle of a view `pane` big (screen pixels) with the room `shape` drawn `scale` times as big. With no
 *  `focus` the room's top left corner is a little in from the view's, as the room is wider than a phone; with one, that pixel as near as
 *  the room lets it be, never showing past a wall. A room that fits along an axis is centred on it. */
export function frameOf(shape: Shape, pane: Pair, { scale, focus }: { scale: number; focus?: Pair }): Pair {
  const r = roomBox(shape);
  const along = ({ from, len, at }: { from: number; len: number; at: number | undefined }, view: number) => {
    if (len + 2 * EDGE <= view) return from + len / 2;
    const [low, high] = [from + view / 2 - EDGE, from + len - view / 2 + EDGE];
    return at === undefined ? low : Math.min(high, Math.max(low, at));
  };
  return [along({ from: r.x, len: r.w, at: focus?.[0] }, pane[0] / scale), along({ from: r.y, len: r.h, at: focus?.[1] }, pane[1] / scale)];
}

/** How far out a pinch goes: the whole room in the view, a little less near; never nearer than the framed size. */
export function farthestOf(shape: Shape, pane: Pair, scale: number): number {
  return Math.min(1, Math.max(0.2, wholeOf(shape, pane, scale) * 0.9));
}

/** The zoom that just fits the whole room in the view. */
export function wholeOf(shape: Shape, pane: Pair, scale: number): number {
  const r = roomBox(shape);
  return Math.min(pane[0] / (r.w + 2 * EDGE), pane[1] / (r.h + 2 * EDGE)) / scale;
}
