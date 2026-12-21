// Onboarding's progress and what of it is open: the first screen that picks the mode, or the steps' modal. Done-ness comes from the daemon
// (steps.ts); this browser keeps only that it has opened once, the step it was closed on, that the mode was picked and a hidden card.
import { useAccounts, useAgents, useFoundLogins, usePending, useRepos, useSetupScan, useStatus, useWrite } from '@handline/app-data';
import { useEffect, useSyncExternalStore } from 'react';
import { useJoined, useOwnJoined } from '#src/connection/clusters.tsx';
import { setAppMode, type AppMode } from '#src/layout/appMode.ts';
import { read, write } from '#src/persist/kv.ts';
import { listeners } from '#src/persist/store.ts';
import { aiRows, resumeAt, STEPS, stepsDone } from '#src/onboarding/data/steps.ts';

/** bringPassed: Bring or Skip was pressed on Bring your setup, which is then done whatever is left to bring. */
type Kept = { opened: boolean; step: number; cardHidden: boolean; bringPassed: boolean };
// Renamed when Bring your setup became step 2, so a kept step number never points at another step.
const KEY = 'onboarding-steps';
const FRESH: Kept = { opened: false, step: 0, cardHidden: false, bringPassed: false };
const clamp = (step: number) => Math.min(Math.max(step, 0), STEPS.length - 1);
const permission = (): NotificationPermission | 'unsupported' =>
  typeof Notification === 'undefined' ? 'unsupported' : Notification.permission;

let kept: Kept = { ...FRESH, ...read<Partial<Kept>>(KEY, {}) };
let open = false;
let picking = false;
let inviting = false;
let notify = permission();
const { emit, subscribe } = listeners();
const keep = (patch: Partial<Kept>) => {
  kept = { ...kept, ...patch };
  write(KEY, kept);
  emit();
};

// The permission can change outside the page (the system settings); where the browser reports it, every screen follows.
void navigator.permissions
  ?.query({ name: 'notifications' })
  .then((p) => {
    p.onchange = () => {
      notify = permission();
      emit();
    };
  })
  .catch(() => {});

/** Opens the modal at `step`, or where the person left it. */
export const openOnboarding = (step?: number) => {
  open = true;
  keep({ opened: true, ...(step !== undefined && { step: clamp(step) }) });
};
/** Closes the modal; its step is kept for Continue. */
export const closeOnboarding = () => {
  open = false;
  emit();
};
/** The first screen's pick: the app turns to that mode and the steps open over it. */
export const pickMode = (mode: AppMode, step: number) => {
  setAppMode(mode);
  picking = false;
  openOnboarding(step);
};
export const useOnboardingOpen = () => useSyncExternalStore(subscribe, () => open);
/** While Join with a link is open the first screen waits behind it; a join made ends it, as the cluster joined is the board then. */
export const joining = ({ open: on, joined = false }: { open: boolean; joined?: boolean }) => {
  inviting = on;
  if (joined) picking = false;
  emit();
};
export const useModePickOpen = () => useSyncExternalStore(subscribe, () => picking && !inviting);
/** Till the first screen's pick, Join with a link open or not: the bar shows no mode yet. */
export const useModeUnpicked = () => useSyncExternalStore(subscribe, () => picking);
const useKept = () => useSyncExternalStore(subscribe, () => kept);
const useNotify = () => useSyncExternalStore(subscribe, () => notify);

export const resetOnboardingForTest = () => {
  kept = { ...FRESH };
  open = false;
  picking = false;
  inviting = false;
  notify = permission();
  write(KEY, undefined);
  emit();
};

export function useOnboarding() {
  const k = useKept();
  const perm = useNotify();
  const status = useStatus();
  const accounts = useAccounts();
  const repos = useRepos();
  const agents = useAgents();
  // Read until the step is passed, so Continue and the count know of it; once passed nothing scans the person's folders again.
  const scan = useSetupScan({ enabled: !k.bringPassed });
  // Shown while the scan finds something to bring; a daemon that does not scan, or a scan that failed, leaves it out.
  const bringShown = (scan.data?.kinds.length ?? 0) > 0;
  const loaded = status.isSuccess && accounts.isSuccess && repos.isSuccess && agents.isSuccess;
  const done = stepsDone({
    accounts: accounts.data?.accounts ?? [],
    repos: repos.data?.repos.length ?? 0,
    agents: agents.data?.agents.length ?? 0,
    brought: k.bringPassed || !bringShown,
  });
  const doneCount = STEPS.filter((s) => done[s]).length;
  const allDone = doneCount === STEPS.length;
  const resumeStep = resumeAt(done, k.step);
  // A Mac in a joined cluster works on that cluster's board: its own board's setup is not asked of it.
  const others = useJoined().length > 0;
  const ownJoined = useOwnJoined();
  const joined = others || ownJoined;
  // The first screen opens by itself once; an install that already has agents is not walked through it.
  const fresh = loaded && !k.opened && !allDone && !agents.data?.agents.length;
  useEffect(() => {
    if (!fresh) return;
    picking = true;
    keep({ opened: true });
  }, [fresh]);
  return {
    loaded,
    steps: STEPS.map((id) => ({ id, done: done[id] })),
    done,
    doneCount,
    total: STEPS.length,
    allDone,
    /** The step the modal shows. */
    step: k.step,
    /** The step Continue opens. */
    resumeStep,
    goTo: (step: number) => keep({ step: clamp(step) }),
    cardVisible: loaded && k.opened && !allDone && !k.cardHidden && !joined, // eslint-disable-line no-restricted-syntax -- each part is one named flag
    hideCard: () => keep({ cardHidden: true }),
    bringShown: bringShown || scan.isLoading,
    passBring: () => keep({ bringPassed: true }),
    notify: perm,
    askNotify: async () => {
      if (typeof Notification === 'undefined') return;
      try {
        await Notification.requestPermission();
      } finally {
        notify = permission();
        emit();
      }
    },
  };
}

/** The AI tools on this Mac: a row per vendor, and the use of a login found here. A new login is its window's (useLoginWindow). */
export function useAiTools() {
  const status = useStatus();
  const accounts = useAccounts();
  const found = useFoundLogins();
  const adopt = useWrite('account.adopt');
  return {
    loading: !status.isSuccess || !accounts.isSuccess || found.isLoading,
    rows: aiRows({ vendors: status.data?.vendors ?? [], found: found.data ?? [], accounts: accounts.data?.accounts ?? [] }),
    /** True while a found login is being taken. */
    busy: usePending('account.adopt').length > 0,
    /** Uses a codex login found on this Mac as it is; the new account is logged in when this resolves. The daemon names it. */
    adopt: (vendor: string, source: string) => adopt.mutateAsync({ vendor, source }).then((r) => r.account),
  };
}
