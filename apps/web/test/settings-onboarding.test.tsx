import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

vi.stubGlobal('Notification', { permission: 'default', requestPermission: async () => 'granted' });
const ok = (data: unknown) => ({ isSuccess: true, isPending: false, isFetching: false, data });
const machine = { accounts: [] as object[], missing: [] as object[], repos: 0, agents: 0, push: {} as Record<string, boolean> };
const set = vi.fn();
vi.mock('@handline/app-react', async (real) => ({ ...(await real<object>()), useMe: () => 'me', useHello: () => undefined }));
vi.mock('@handline/app-data', () => ({
  useStatus: () => ok({ missing_tools: machine.missing, vendors: [] }),
  useAccounts: () => ok({ accounts: machine.accounts }),
  useMyAccounts: () => machine.accounts,
  useRepos: () => ok({ repos: Array.from({ length: machine.repos }, () => ({})) }),
  useAgents: () => ok({ agents: Array.from({ length: machine.agents }, () => ({})) }),
  useFoundLogins: () => ({ isLoading: false, data: [] }),
  useGithub: () => ({ data: undefined }),
  useMembers: () => ({ q: { isPending: false, isError: false }, joined: [], invites: [] }),
  useSetupScan: () => ({ isLoading: false, data: undefined }),
  useSettings: () => ok({ values: machine.push }),
  usePending: () => [],
  useWrite: () => ({ mutateAsync: vi.fn(), mutate: set, isPending: false }),
  useRead: (method: string) =>
    method === 'settings.list'
      ? ok({
          settings: ['push_sound'].map((key) => ({
            key,
            label: key,
            group: 'Notifications',
            kind: 'bool',
            value: machine.push[key] ?? null,
            default: true,
          })),
        })
      : ok({ folders: [{}, {}], nodes: [], people: [] }),
  classify: (e: unknown) => e,
  sentence: String,
}));
const connect = vi.hoisted(() => vi.fn());
vi.mock('#src/usage/ConnectTool.tsx', () => ({ openConnectTool: connect }));
import { resetOnboardingForTest } from '#src/onboarding/data/progress.ts';
import { NotificationsTab } from '#src/settings/NotificationsTab.tsx';
import { OnboardingTab } from '#src/settings/OnboardingTab.tsx';

let root: Root;
let el: HTMLElement;
const mount = async (ui: React.ReactNode) => {
  el = document.createElement('div');
  document.body.append(el);
  root = createRoot(el);
  await act(async () => root.render(ui));
};
beforeEach(() => {
  resetOnboardingForTest();
  Object.assign(machine, {
    accounts: [{ login_state: 'ok' }],
    repos: 0,
    agents: 0,
    push: {},
  });
  set.mockClear();
});
afterEach(() => act(() => root.unmount()));

describe('Settings > Onboarding', () => {
  it('shows which items are done and the count', async () => {
    await mount(<OnboardingTab go={() => {}} />);
    expect(el.textContent).toContain('1 of 3 done');
    expect(el.querySelector('[data-step=ai] [aria-label=Done]')).not.toBeNull();
    expect(el.querySelector('[data-step=folder] [aria-label=Done]')).toBeNull();
  });
  it("opens an open item's own way from its button", async () => {
    machine.accounts = [];
    await mount(<OnboardingTab go={() => {}} />);
    await act(async () => (el.querySelector('[data-step=ai] button') as HTMLElement).click());
    expect(connect).toHaveBeenCalledWith({ vendor: 'claude', accounts: [] });
  });
});

describe('Settings > Notifications', () => {
  it('turns the sound off, on by default', async () => {
    await mount(<NotificationsTab />);
    const sw = [...el.querySelectorAll('[role=switch]')];
    expect(sw.map((s) => s.getAttribute('aria-checked'))).toEqual(['true']);
    await act(async () => (sw[0] as HTMLElement).click());
    expect(set).toHaveBeenCalledWith({ key: 'push_sound', value: false });
  });
  it('offers to allow the browser and has no test button', async () => {
    await mount(<NotificationsTab />);
    expect(el.textContent).toContain('Allow notifications');
    expect([...el.querySelectorAll('button')].some((b) => b.textContent === 'Send')).toBe(false);
  });
});
