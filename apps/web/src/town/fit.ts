// An office's room: a roomy team office is its floor of rooms (plan.ts); the HQ's and a compact team office are one box (room.ts) shaped
// like a 4:3 screen, the people to a row whose room comes nearest, then floor added across or in depth until the picture is 4:3, worked
// out from its size alone so spots stay put.
import { layoutOf } from '#src/town/layout.ts';
import type { House, Person } from '#src/town/model.ts';
import { planOf } from '#src/town/plan.ts';
import { roomOf, type Room } from '#src/town/room.ts';
import { viewOf } from '#src/town/view.ts';

/** How a team's office is laid out: compact, one box; roomy, a floor of rooms. */
export type Density = 'compact' | 'roomy';

const ASPECT = 4 / 3;
const COLS = [2, 3, 4, 5, 6, 7, 8];

const aspectOf = (room: Room) => {
  const v = viewOf(room);
  return v.w / v.h;
};
const off = (room: Room) => Math.abs(Math.log(aspectOf(room) / ASPECT));

/** The room for a house; the HQ's picture 4:3, with its free spot where one more person would stand once the room reshapes for them.
 *  The screens of `dark` stay dark (a team's; the HQ has none); `density` and the arrangement `layout` (layout.ts) are a team office's. */
export function fittedRoom(house: House, dark: ReadonlySet<string> = new Set(), density?: Density, layout = 0): Room {
  if (!house.hq) return density === 'compact' ? shaped(house, dark) : planOf(house, dark, layoutOf(layout));
  const room = shaped(house);
  const next: Person = { key: '', name: '', activity: 'working', doing: null, queue: 0, cached: false };
  const spot = shaped({ ...house, people: [...house.people, next] }).places.find((p) => p.person === next);
  return spot ? { ...room, join: [spot.x, spot.z] } : room;
}

function shaped(house: House, dark: ReadonlySet<string> = new Set()): Room {
  // Everyone on the sofas, the most room a team can need: the shape is the team's size's, not who rests where right now.
  const base: House = house.hq
    ? house
    : { ...house, lead: null, people: house.people.map((p) => ({ ...p, activity: 'resting', cached: false })) };
  const cols = COLS.reduce((a, b) => (off(roomOf(base, b)) < off(roomOf(base, a)) ? b : a));
  const fit = { w: 0, d: 0 };
  for (let k = 0, room = roomOf(base, cols); k < 4; k++, room = roomOf(base, cols, fit)) {
    const a = aspectOf(room);
    fit.d = Math.max(fit.d, room.d);
    if (a < ASPECT) fit.w += room.w * (ASPECT / a - 1);
    else fit.d = room.d * (a / ASPECT);
  }
  return roomOf(house, cols, fit, dark);
}
