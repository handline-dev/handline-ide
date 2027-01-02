// Onboarding after the first run (firstRun.ts): the sidebar's Get started checklist and Bring your setup's modal. Done-ness comes from
// the daemon (steps.ts); this browser keeps only that the first run has opened once, that the checklist is hidden and Bring was passed.
import {
  useAccounts,
  useAgents,
  useFoundLogins,
  useGithub,
  useMyAccounts,
  usePending,
  useRead,
  useRepos,
  useSetupScan,
  useStatus,
  useWrite,
} from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { useEffect, useSyncExternalStore } from 'react';
import { useJoined, useOwnJoined } from '#src/connection/clusters.tsx';
import { useMissing } from '#src/install/install.tsx';
import { read, write } from '#src/persist/kv.ts';
import { listeners } from '#src/persist/store.ts';
import { aiRows, checklist, type Path } from '#src/onboarding/data/steps.ts';
import { useScreenGrants } from '#src/settings/data/macAccess.ts';
import { startFirstRun } from '#src/onboarding/data/firstRun.ts';

/** hidden: Hide was pressed on the checklist. bringPassed: Bring or Skip was pressed on Bring your setup, which is then done whatever is
 *  left to bring. */
type Kept = { opened: boolean; hidden: boolean; bringPassed: boolean };
const KEY = 'onboarding-steps';
const FRESH: Kept = { opened: false, hidden: false, bringPassed: false };
const permission = (): NotificationPermission | 'unsupported' =>
  typeof Notification === 'undefined' ? 'unsupported' : Notification.permission;

let kept: Kept = { ...FRESH, ...read<Partial<Kept>>(KEY, {}) };
let open = false;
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

/** Opens Bring your setup. */
export const openOnboarding = () => {
  open = true;
  emit();
};
export const closeOnboarding = () => {
  open = false;
  emit();
};
/** Shows the checklist again after Hide. */
export const showChecklist = () => keep({ hidden: false });
export const useOnboardingOpen = () => useSyncExternalStore(subscribe, () => open);
const useKept = () => useSyncExternalStore(subscribe, () => kept);
const useNotify = () => useSyncExternalStore(subscribe, () => notify);

export const resetOnboardingForTest = () => {
  kept = { ...FRESH };
  open = false;
  notify = permission();
  write(KEY, undefined);
  emit();
};

export function useOnboarding() {
  const k = useKept();
  const perm = useNotify();
  const { read: grants, reading: grantsOut } = useScreenGrants();
  const status = useStatus();
  const accounts = useAccounts();
  const mine = useMyAccounts();
  const repos = useRepos();
  const agents = useAgents();
  const me = useMe();
  const people = useRead('people.list', {});
  const github = useGithub().data;
  const signedIn = (github?.connections ?? []).some((c) => c.person === me && c.state !== 'disconnecting');
  const ghMissing = useMissing('gh') !== null;
  // Read until the step is passed; once passed nothing scans the person's folders again.
  const scan = useSetupScan({ enabled: !k.bringPassed });
  // Shown while the scan finds something to bring; a daemon that does not scan, or a scan that failed, leaves it out.
  const bringShown = (scan.data?.kinds.length ?? 0) > 0;
  const answered = status.isSuccess && accounts.isSuccess && repos.isSuccess && agents.isSuccess;
  // The Mac grants are waited for too, so their item does not appear after the count was shown.
  const loaded = answered && !grantsOut;
  // A Mac in a joined cluster works on that cluster's board, so it is on the invited path.
  const others = useJoined().length > 0;
  const ownJoined = useOwnJoined();
  const path: Path = others || ownJoined ? 'invite' : 'own';
  const list = checklist({
    path,
    hidden: k.hidden,
    facts: {
      connected: mine.some((a) => a.login_state === 'ok'),
      repos: repos.data?.repos.length ?? 0,
      agents: agents.data?.agents.length ?? 0,
      look: !!people.data?.people.find((p) => p.key === me)?.look,
      github: status.data?.github_remote ? signedIn && !ghMissing : undefined,
      // Accessibility only counts where the helper reports it.
      mac: grants && grants.screen === true && grants.accessibility !== false && perm === 'granted',
    },
  });
  // The first run opens by itself once; an install that already has agents is not walked through it.
  const fresh = loaded && !k.opened && !agents.data?.agents.length;
  useEffect(() => {
    if (!fresh) return;
    startFirstRun();
    keep({ opened: true });
  }, [fresh]);
  return {
    loaded,
    path,
    ...list,
    /** The checklist is on screen. */
    shown: loaded && k.opened && list.shown,
    hidden: k.hidden,
    hide: () => keep({ hidden: true }),
    bringShown: bringShown && !k.bringPassed,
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
