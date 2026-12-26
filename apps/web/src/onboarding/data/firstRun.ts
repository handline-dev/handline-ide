// The first run: full-window steps before the app (Welcome, Sign in for an invited person, Town or IDE, the Mac permissions). Where it
// stands is kept in this browser, so a window closed in the middle opens on the same step.
import { read, write } from '#src/persist/kv.ts';
import { listeners } from '#src/persist/store.ts';
import { useSyncExternalStore } from 'react';
import type { ShellApi } from '@handline/app-core/shared';

export type FirstStep = 'welcome' | 'signin' | 'view' | 'permissions';
/** invite: joins a team with a Handline account; own: a team on this Mac, no account. */
export type FirstPath = 'invite' | 'own' | 'link';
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
  if (run.path === 'link') return run.permissions ? ['view', 'permissions'] : ['view'];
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

export const startFirstRun = () => {
  pendingApproval = null;
  approvalPath = false;
  set({ ...CLOSED, at: 'welcome' });
};
export const pickPath = (path: FirstPath, { permissions }: { permissions: boolean }) =>
  set({ path, permissions, at: path === 'invite' ? 'signin' : 'view' });
/** Whether the sign-in step shows its approval page, whose own Cancel is the way out (not kept: a reload starts the step again). */
let approving = false;
export const hideBack = (on: boolean) => {
  approving = on;
  emit();
};
export const useBackHidden = () => useSyncExternalStore(subscribe, () => approving);
export const goStep = (at: FirstStep) => set({ at });
export const setTeam = (team: TeamLink | null) => set({ team });
export const joinedByLink = (team: TeamLink, { permissions }: { permissions: boolean }) =>
  set({ path: 'link', team, permissions, at: 'view' });

/** Open Handline on an invite page: the sign-in to open that team, inside the first run when it is on, else over the app. */
// Inside the first run the permissions step stays on: a step whose grants are all on shows only Continue.
type PendingApproval = Extract<Awaited<ReturnType<NonNullable<ShellApi['accountOpenTeam']>>>, { status: 'approval' }>;
let pendingApproval: PendingApproval | null = null;
let approvalPath = false;
export const useApprovalPath = () => useSyncExternalStore(subscribe, () => approvalPath);
export const takeApproval = () => {
  const approval = pendingApproval;
  pendingApproval = null;
  return approval;
};
export const openTeamLink = (team: TeamLink, options?: { approval: PendingApproval }) => {
  pendingApproval = options?.approval ?? null;
  approvalPath = !!options?.approval;
  set(
    state.at !== null
      ? { team, path: 'invite', permissions: true, at: 'signin' }
      : { ...CLOSED, team, path: 'invite', byLink: true, at: 'signin' },
  );
};

/** The step after `at` on this path, or null at the last one. */
export function nextOf(run: FirstRun, at: FirstStep): FirstStep | null {
  const steps = stepsOf(run);
  return steps[steps.indexOf(at) + 1] ?? null;
}

export const closeFirstRun = () => {
  pendingApproval = null;
  approvalPath = false;
  set({ at: null });
};

export const resetFirstRunForTest = () => {
  pendingApproval = null;
  approvalPath = false;
  state = { ...CLOSED };
  write(KEY, undefined);
  emit();
};
