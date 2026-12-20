import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

vi.stubGlobal('Notification', { permission: 'default', requestPermission: async () => 'granted' });
const ok = (data: unknown) => ({ isSuccess: true, isPending: false, isFetching: false, data });
const machine = { accounts: [] as object[], missing: [] as object[], repos: 0, agents: 0, push: {} as Record<string, boolean> };
const set = vi.fn();
vi.mock('@handline/app-data', () => ({
  useStatus: () => ok({ missing_tools: machine.missing, vendors: [] }),
  useAccounts: () => ok({ accounts: machine.accounts }),
  useRepos: () => ok({ repos: Array.from({ length: machine.repos }, () => ({})) }),
  useAgents: () => ok({ agents: Array.from({ length: machine.agents }, () => ({})) }),
  useFoundLogins: () => ({ isLoading: false, data: [] }),
  useSetupScan: () => ({ isLoading: false, data: undefined }),
  useSettings: () => ok({ values: machine.push }),
  useAnswered: () => [],
  usePending: () => [],
  useWrite: () => ({ mutateAsync: vi.fn(), mutate: set, isPending: false }),
  useRead: (method: string) =>
    method === 'settings.list'
      ? ok({
          settings: ['push_allow', 'push_decide', 'push_review', 'push_done', 'push_by_hand', 'push_sound'].map((key) => ({
            key,
            label: key,
            group: 'Notifications',
            kind: 'bool',
            value: machine.push[key] ?? null,
            default: true,
          })),
        })
      : ok({ folders: [{}, {}], nodes: [] }),
  classify: (e: unknown) => e,
  sentence: String,
}));
import { openOnboarding, resetOnboardingForTest } from '#src/onboarding/data/progress.ts';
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
  openOnboarding(1);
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
  it('shows which of the four are done, the count, and where Continue opens', async () => {
    await mount(<OnboardingTab go={() => {}} />);
    expect(el.textContent).toContain('2 of 4 done');
    expect(el.querySelector('[data-step=ai] [aria-label=Done]')).not.toBeNull();
    expect(el.querySelector('[data-step=tools]')).toBeNull();
    expect(el.querySelector('[data-step=project]')?.textContent).toContain('None yet · 2 found on this Mac');
    expect(el.textContent).toContain('Continue onboarding');
    expect(el.textContent).toContain('Opens where you left off: Workspace.');
  });
  it('leads each item to its own page', async () => {
    const go = vi.fn();
    await mount(<OnboardingTab go={go} />);
    await act(async () => (el.querySelector('[data-step=ai] button') as HTMLElement).click());
    expect(go).toHaveBeenCalledWith('accounts');
  });
});

describe('Settings > Notifications', () => {
  it('turns one kind off for every device, the others and the sound staying on by default', async () => {
    await mount(<NotificationsTab />);
    const sw = [...el.querySelectorAll('[role=switch]')];
    expect(sw.map((s) => s.getAttribute('aria-checked'))).toEqual(['true', 'true', 'true', 'true', 'true', 'true']);
    await act(async () => (sw[2] as HTMLElement).click());
    expect(set).toHaveBeenCalledWith({ key: 'push_review', value: false });
    await act(async () => (sw[5] as HTMLElement).click());
    expect(set).toHaveBeenCalledWith({ key: 'push_sound', value: false });
  });
  it('offers to allow the browser, and sends no test before it is allowed', async () => {
    await mount(<NotificationsTab />);
    expect(el.textContent).toContain('Allow notifications');
    expect([...el.querySelectorAll('button')].find((b) => b.textContent === 'Send')?.disabled).toBe(true);
  });
});
