// The first run: full-window steps before the app (Welcome, Sign in for an invited person, Town or IDE, the Mac permissions). Where it
// stands is kept in this browser, so a window closed in the middle opens on the same step.
import { read, write } from '#src/persist/kv.ts';
import { listeners } from '#src/persist/store.ts';
import { useSyncExternalStore } from 'react';

export type FirstStep = 'welcome' | 'signin' | 'view' | 'permissions';
/** invite: joins a team with a Handline account; own: a team on this Mac, no account. */
export type FirstPath = 'invite' | 'own';
export type TeamLink = { id: string; name: string };

/** at: the step shown, null once finished or never opened. byLink: opened by Open Handline over an app already set up, so it ends with the
 *  team opened. permissions: the Mac had grants to ask when the path was picked, fixed then so the bars never jump. */
export type FirstRun = {
  at: FirstStep | null;
  path: FirstPath | null;
  team: TeamLink | null;
  byLink: boolean;
  permissions: boolean;
};

const KEY = 'first-run';
const CLOSED: FirstRun = { at: null, path: null, team: null, byLink: false, permissions: false };
let state: FirstRun = { ...CLOSED, ...read<Partial<FirstRun>>(KEY, {}) };
const { emit, subscribe } = listeners();
const set = (patch: Partial<FirstRun>) => {
  state = { ...state, ...patch };
  write(KEY, state);
  emit();
};

/** The steps of a path, Welcome first. An invite opened by a link over an app already set up asks only the sign-in. */
export function stepsOf(run: Pick<FirstRun, 'path' | 'byLink' | 'permissions'>): FirstStep[] {
  if (run.byLink) return ['signin'];
  const steps: FirstStep[] = ['welcome'];
  if (run.path === 'invite') steps.push('signin');
  steps.push('view');
  if (run.permissions) steps.push('permissions');
  return steps;
}

export const useFirstRun = () => useSyncExternalStore(subscribe, () => state);
export const firstRunNow = () => state;
/** Whether the first run is on screen: the app's mode is not picked yet while it is. */
export const useFirstRunOpen = () => useSyncExternalStore(subscribe, () => state.at !== null);

export const startFirstRun = () => set({ ...CLOSED, at: 'welcome' });
export const pickPath = (path: FirstPath, { permissions }: { permissions: boolean }) =>
  set({ path, permissions, at: path === 'invite' ? 'signin' : 'view' });
export const goStep = (at: FirstStep) => set({ at });
export const setTeam = (team: TeamLink | null) => set({ team });

/** Open Handline on an invite page: the sign-in to open that team, inside the first run when it is on, else over the app. */
// Inside the first run the permissions step stays on: a step whose grants are all on shows only Continue.
export const openTeamLink = (team: TeamLink) =>
  set(
    state.at !== null
      ? { team, path: 'invite', permissions: true, at: 'signin' }
      : { ...CLOSED, team, path: 'invite', byLink: true, at: 'signin' },
  );

/** The step after `at` on this path, or null at the last one. */
export function nextOf(run: FirstRun, at: FirstStep): FirstStep | null {
  const steps = stepsOf(run);
  return steps[steps.indexOf(at) + 1] ?? null;
}

export const closeFirstRun = () => set({ at: null });

export const resetFirstRunForTest = () => {
  state = { ...CLOSED };
  write(KEY, undefined);
  emit();
};
