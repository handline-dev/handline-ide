import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

vi.stubGlobal('Notification', { permission: 'default', requestPermission: async () => 'granted' });
const ok = (data: unknown) => ({ isSuccess: true, isPending: false, data });
const machine = { accounts: [] as object[], missing: [] as object[], repos: 0, agents: 0 };
vi.mock('@handline/app-data', () => ({
  useStatus: () => ok({ missing_tools: machine.missing, vendors: [] }),
  useAccounts: () => ok({ accounts: machine.accounts }),
  useRepos: () => ok({ repos: Array.from({ length: machine.repos }, () => ({})) }),
  useAgents: () => ok({ agents: Array.from({ length: machine.agents }, () => ({})) }),
  useFoundLogins: () => ({ isLoading: false, data: [] }),
  useSetupScan: () => ({ isLoading: false, data: undefined }),
  useWrite: () => ({ mutateAsync: vi.fn() }),
}));
import {
  firstRunNow,
  goStep,
  openTeamLink,
  pickPath,
  resetFirstRunForTest,
  stepsOf,
  useFirstRunOpen,
} from '#src/onboarding/data/firstRun.ts';
import { openOnboarding } from '#src/onboarding/data/progress.ts';
import { closeOnboarding, resetOnboardingForTest, useOnboarding, useOnboardingOpen } from '#src/onboarding/data/progress.ts';

const seen = {} as { open: boolean; picking: boolean; o: ReturnType<typeof useOnboarding> };
function Probe({ into }: { into: typeof seen }) {
  Object.assign(into, { open: useOnboardingOpen(), picking: useFirstRunOpen(), o: useOnboarding() });
  return null;
}
let root: Root;
const mount = async () => {
  const el = document.createElement('div');
  document.body.append(el);
  root = createRoot(el);
  await act(async () => root.render(<Probe into={seen} />));
};
beforeEach(() => {
  resetOnboardingForTest();
  resetFirstRunForTest();
  Object.assign(machine, { accounts: [], repos: 0, agents: 0 });
});
afterEach(() => act(() => root.unmount()));

describe('useOnboarding', () => {
  it('opens the first run by itself the first time, then the sidebar card once the steps are closed', async () => {
    await mount();
    expect([seen.picking, seen.open]).toEqual([true, false]);
    await act(async () => openOnboarding(0));
    expect(seen.open).toBe(true);
    await act(async () => closeOnboarding());
    expect(seen.open).toBe(false);
    expect([seen.o.doneCount, seen.o.total, seen.o.cardVisible]).toEqual([1, 4, true]);
  });
  it('does not open again after the first time, and keeps the step it was left on', async () => {
    await mount();
    await act(async () => goStep('view'));
    await act(async () => openOnboarding(0));
    await act(async () => seen.o.goTo(2));
    await act(async () => closeOnboarding());
    act(() => root.unmount());
    await mount();
    // The first run left in the middle comes back on its step; the steps' modal stays closed.
    expect([seen.open, seen.picking, firstRunNow().at]).toEqual([false, true, 'view']);
    expect(seen.o.resumeStep).toBe(2);
  });
  it('never opens on a machine that already has agents', async () => {
    machine.agents = 1;
    await mount();
    expect([seen.open, seen.picking]).toEqual([false, false]);
    expect(seen.o.cardVisible).toBe(false);
  });
  it('hides the card when closed, and when everything is done', async () => {
    await mount();
    await act(async () => seen.o.hideCard());
    expect(seen.o.cardVisible).toBe(false);
    resetOnboardingForTest();
    Object.assign(machine, { accounts: [{ login_state: 'ok' }], repos: 1, agents: 1 });
    await act(async () => seen.o.goTo(0));
    expect([seen.o.allDone, seen.o.cardVisible]).toEqual([true, false]);
  });
});

describe('first run', () => {
  it('asks the sign-in only of an invited person and the permissions only when some were off', () => {
    pickPath('own', { permissions: false });
    expect([firstRunNow().at, stepsOf(firstRunNow())]).toEqual(['view', ['welcome', 'view']]);
    pickPath('invite', { permissions: true });
    expect([firstRunNow().at, stepsOf(firstRunNow())]).toEqual(['signin', ['welcome', 'signin', 'view', 'permissions']]);
  });
  it('opens an invite link over a finished app as the sign-in alone', () => {
    openTeamLink({ id: 't', name: 'Solar Meadow' });
    expect([firstRunNow().at, stepsOf(firstRunNow())]).toEqual(['signin', ['signin']]);
  });
});
