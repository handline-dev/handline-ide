import { afterEach, expect, it, vi } from 'vitest';

const { goPage } = vi.hoisted(() => ({ goPage: vi.fn() }));
vi.mock('#src/layout/openTab.tsx', () => ({ goPage }));
vi.mock('#src/connection/clusters.tsx', () => ({ spaceOf: (id: string, page: string) => `${id}/${page}` }));
vi.mock('#src/settings/open.ts', () => ({ openSettings: vi.fn() }));
vi.mock('#src/settings/data/litDevice.ts', () => ({ HERE: 'here', lightDevice: vi.fn() }));
vi.mock('#src/ui/toast.tsx', () => ({ toast: vi.fn() }));
import { firstRunNow, resetFirstRunForTest, startFirstRun } from '#src/onboarding/data/firstRun.ts';
import { landJoined } from '#src/onboarding/landJoined.ts';

afterEach(() => {
  resetFirstRunForTest();
  goPage.mockClear();
});

it('continues setup when it is open, otherwise opens the team', () => {
  startFirstRun();
  landJoined({ id: 'team', name: 'Team' });
  expect(firstRunNow()).toMatchObject({ at: 'view', path: 'link', team: { id: 'team', name: 'Team' } });
  expect(goPage).not.toHaveBeenCalled();
  resetFirstRunForTest();
  landJoined({ id: 'team', name: 'Team' });
  expect(goPage).toHaveBeenCalledWith('team/welcome', 'Team');
});
