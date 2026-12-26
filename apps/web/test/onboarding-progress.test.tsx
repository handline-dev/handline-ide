import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

vi.stubGlobal('Notification', { permission: 'default', requestPermission: async () => 'granted' });
const ok = (data: unknown) => ({ isSuccess: true, isPending: false, data });
const machine = { accounts: [] as object[], missing: [] as object[], repos: 0, agents: 0, look: false, joined: false };
vi.mock('@handline/app-react', async (real) => ({ ...(await real<object>()), useMe: () => 'me' }));
vi.mock('#src/connection/clusters.tsx', () => ({ useJoined: () => (machine.joined ? [{}] : []), useOwnJoined: () => false }));
vi.mock('@handline/app-data', () => ({
  useStatus: () => ok({ missing_tools: machine.missing, vendors: [] }),
  useAccounts: () => ok({ accounts: machine.accounts }),
  useMyAccounts: () => machine.accounts,
  useRead: () => ok({ people: [{ key: 'me', ...(machine.look && { look: {} }) }] }),
  useRepos: () => ok({ repos: Array.from({ length: machine.repos }, () => ({})) }),
  useAgents: () => ok({ agents: Array.from({ length: machine.agents }, () => ({})) }),
  useFoundLogins: () => ({ isLoading: false, data: [] }),
  useGithub: () => ({ data: undefined }),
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
import { resetOnboardingForTest, showChecklist, useOnboarding } from '#src/onboarding/data/progress.ts';

const seen = {} as { picking: boolean; o: ReturnType<typeof useOnboarding> };
function Probe({ into }: { into: typeof seen }) {
  Object.assign(into, { picking: useFirstRunOpen(), o: useOnboarding() });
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
  Object.assign(machine, { accounts: [], repos: 0, agents: 0, look: false, joined: false });
});
afterEach(() => act(() => root.unmount()));

describe('useOnboarding', () => {
  it('opens the first run by itself the first time, then shows Get started with the folder first', async () => {
    await mount();
    expect(seen.picking).toBe(true);
    expect([seen.o.path, seen.o.items.map((i) => i.id), seen.o.shown]).toEqual(['own', ['folder', 'ai', 'look'], true]);
  });
  it('does not open again after the first time, and comes back on the step it was left on', async () => {
    await mount();
    await act(async () => goStep('view'));
    act(() => root.unmount());
    await mount();
    expect([seen.picking, firstRunNow().at]).toEqual([true, 'view']);
  });
  it('never opens on a machine that already has agents', async () => {
    machine.agents = 1;
    await mount();
    expect(seen.picking).toBe(false);
  });
  it('lists only the AI tool and the look for an invited person, ticking what is true', async () => {
    Object.assign(machine, { joined: true, accounts: [{ login_state: 'ok' }] });
    await mount();
    expect(seen.o.items).toEqual([
      { id: 'ai', done: true },
      { id: 'look', done: false },
    ]);
    expect([seen.o.doneCount, seen.o.total]).toEqual([1, 2]);
  });
  it('hides on Hide, kept over a reload, and comes back from Settings', async () => {
    await mount();
    await act(async () => seen.o.hide());
    expect(seen.o.shown).toBe(false);
    act(() => root.unmount());
    await mount();
    expect([seen.o.shown, seen.o.hidden]).toEqual([false, true]);
    await act(async () => showChecklist());
    expect(seen.o.shown).toBe(true);
  });
  it('goes away by itself once everything is done', async () => {
    Object.assign(machine, { accounts: [{ login_state: 'ok' }], repos: 1, agents: 1, look: true });
    await mount();
    expect([seen.o.allDone, seen.o.shown]).toEqual([true, false]);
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
