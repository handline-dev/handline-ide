// The one owner of Back and Forward. A step is the layout on screen and, while the town is open, where the founder is in it. A move
// pushes a step, any other change rewrites the one it is on, and Back and Forward hand a step to the screens without pushing. Kept in
// memory only: a reload starts with the saved layout as its one step.
import { createStore } from '#src/persist/store.ts';
import { dropTabs, type Node } from '#src/layout/tree.ts';
import { canMove, move, push, remap, rewrite, start, type Steps } from '#src/layout/steps.ts';
import { closeTop, modalOpen } from '#src/ui/backCloses.ts';

/** Where the founder is in the town (town/history.ts), which this file only keeps. */
type Place = unknown;
/** `visit`: which opening of the town the place is from; the town's Back stops at the first step of its own visit. */
type TownAt = { place: Place; visit: number };
export type Step = { layout: Node; town?: TownAt };

let steps: Steps<Step> | null = null;
const changed = createStore(0);
let town: TownAt | undefined;
let visits = 0;
let onLayout: ((layout: Node) => void) | null = null;
let onTown: ((place: Place) => void) | null = null;

function set(next: Steps<Step>) {
  steps = next;
  changed.set(changed.get() + 1);
}
/** What a step shows, without the ids a close makes afresh (the Empty tab it leaves). */
const shows = (n: Node): unknown =>
  n.kind === 'split'
    ? [n.axis, n.ratio, shows(n.a), shows(n.b)]
    : [n.tabs.map((t) => t.opens ?? ''), n.tabs.findIndex((t) => t.id === n.active)];
export const showsSame = (a: Step, b: Step) => JSON.stringify([shows(a.layout), a.town]) === JSON.stringify([shows(b.layout), b.town]);

const record = (step: Step, how: { push: boolean }) => {
  if (!steps) return set(start(step));
  set(how.push ? push(steps, step) : rewrite(steps, step));
};
function go(by: -1 | 1) {
  if (!steps || !canMove(steps, by)) return false;
  set(move(steps, by));
  const step = steps.list[steps.at];
  onLayout?.(step.layout);
  if (step.town && onTown && town) {
    town = { ...town, place: step.town.place };
    onTown(step.town.place);
  }
  return true;
}

export const nav = {
  /** The layout now: a push when it is a move. */
  layout: (layout: Node, how: { push: boolean }) => record({ layout, town }, how),
  /** Tabs closed: gone from every step, and steps that then show the same are one. */
  close: (ids: ReadonlySet<string>) => steps && set(remap(steps, (s) => ({ ...s, layout: dropTabs(s.layout, ids) }), showsSame)),
  /** Back closes the open modal on top first (or takes its own step back). Whether it did anything. */
  back: () => closeTop() || go(-1),
  forward: () => !modalOpen() && go(1),
  /** The screen that draws the layout takes a step's layout; one at a time. */
  drawLayout: (fn: (layout: Node) => void) => {
    onLayout = fn;
    return () => void (onLayout === fn && (onLayout = null));
  },
  /** The town opens at `place`: its changes go in the steps until the returned leave. */
  enterTown: <P>(place: P, draw: (place: P) => void) => {
    town = { place, visit: ++visits };
    onTown = draw as (place: Place) => void;
    return () => {
      if (onTown !== (draw as unknown)) return;
      onTown = null;
      town = undefined;
    };
  },
  /** Where the town is now: a push when it is a step of its own. */
  town: (place: Place, how: { push: boolean }) => {
    if (!town || !steps) return;
    town = { ...town, place };
    record({ layout: steps.list[steps.at].layout, town }, how);
  },
};

const canGo = (by: -1 | 1) => !!steps && canMove(steps, by);
/** Whether the sidebar's Back and Forward have a step to go to. */
export function useCanGo() {
  changed.useValue();
  return { back: canGo(-1), forward: canGo(1) };
}
/** Whether the town's Back has a step of this visit to go back to. */
export function useTownCanGo() {
  changed.useValue();
  const before = steps && steps.list[steps.at - 1];
  return { back: !!town && before?.town?.visit === town.visit, forward: canGo(1) };
}

/** For tests: forget every step. */
export function resetNav() {
  steps = null;
  town = undefined;
}
