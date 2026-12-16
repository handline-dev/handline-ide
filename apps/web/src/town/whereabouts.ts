// Where the founder is in the town: the office it is in, where it stands in each place, and how the city is looked at. The one place
// that holds it, kept on the device, so the town opens again where it was left, after the IDE or a restart.
import { port } from '@handline/app-data/port';
import { read, write } from '#src/persist/kv.ts';
import type { Facing } from '#src/town/founder.tsx';
import type { Spot } from '#src/town/walk.ts';
import type { Pair } from '#src/town/zoom.ts';

/** Where the founder stands in a place; `entry`: where one comes into it, so a place whose door has moved is started at the door. */
export type Stood = { entry: Spot; at: Spot; facing: Facing; seated: boolean };
/** The city's view (camera.tsx): its zoom level, where its picture sits and where the camera stands across. */
export type Sight = { level: number; o: Pair; eye: number | null };
/** `house`: the office it is in, null in the city; `from`: the office that one is visited from. `stood`: by place, 'city' or a house's key. */
export type Whereabouts = { house: string | null; from: string | null; stood: Record<string, Stood>; sight: Sight };

const KEY = 'town-whereabouts';
/** How long after a change it is saved: a walk is many changes. */
const SAVE_MS = 1000;
const CLOSE_UP: Sight = { level: 1, o: [0, 0], eye: null };

const keyOr = (v: unknown) => (typeof v === 'string' ? v : null);
const isPair = (v: unknown): v is Pair => Array.isArray(v) && v.length === 2 && v.every(Number.isFinite);
const isStood = (v: Partial<Stood> | null): v is Stood =>
  isPair(v?.entry) && isPair(v.at) && ['down', 'up', 'left', 'right'].includes(v.facing ?? '');
const isSight = (v: Partial<Sight> | null | undefined): v is Sight =>
  Number.isFinite(v?.level) && isPair(v?.o) && (v.eye === null || Number.isFinite(v.eye));

/** What was saved, each part that cannot be read left out. */
function saved(): Whereabouts {
  const was = read<Partial<Whereabouts> | null>(KEY, null);
  return {
    house: keyOr(was?.house),
    from: keyOr(was?.from),
    stood: Object.fromEntries(Object.entries(was?.stood ?? {}).filter(([, s]) => isStood(s))),
    sight: isSight(was?.sight) ? was.sight : CLOSE_UP,
  };
}

let now = saved();
let timer: ReturnType<typeof setTimeout> | undefined;
let leaving: (() => void) | undefined;

/** Saves a change not yet saved. Of two windows the last one changed is kept, so one with no change must not save. */
function save() {
  if (timer === undefined) return;
  clearTimeout(timer);
  timer = undefined;
  write(KEY, now);
}
function set(next: Partial<Whereabouts>) {
  now = { ...now, ...next };
  timer ??= setTimeout(save, SAVE_MS);
  leaving ??= port().onLeave(save);
}

export const whereabouts = {
  get: () => now,
  /** Into `house`'s office, visited from `from`'s or not, or out to the city. */
  went: (house: string | null, from: string | null) => {
    if (house !== now.house || from !== now.from) set({ house, from });
  },
  /** Standing in `where`. */
  stood: (where: string, at: Stood) => set({ stood: { ...now.stood, [where]: at } }),
  /** Gone out of `where` by a door: back in, it starts at the entry. */
  left: (where: string) => set({ stood: Object.fromEntries(Object.entries(now.stood).filter(([k]) => k !== where)) }),
  /** Looking at the city so. */
  looked: (sight: Sight) => {
    if (JSON.stringify(sight) !== JSON.stringify(now.sight)) set({ sight });
  },
};
