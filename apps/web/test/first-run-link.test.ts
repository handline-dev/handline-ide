import { afterEach, describe, expect, it } from 'vitest';
import { firstRunNow, joinedByLink, openTeamLink, resetFirstRunForTest, stepsOf, takeApproval } from '#src/onboarding/data/firstRun.ts';

afterEach(resetFirstRunForTest);

describe('joining by link during first run', () => {
  it('continues with view and only the requested permissions step', () => {
    joinedByLink({ id: 'team', name: 'Team' }, { permissions: true });
    expect(firstRunNow().at).toBe('view');
    expect(stepsOf(firstRunNow())).toEqual(['view', 'permissions']);
    joinedByLink({ id: 'team', name: 'Team' }, { permissions: false });
    expect(stepsOf(firstRunNow())).toEqual(['view']);
  });
  it('hands an active approval to the sign-in page once', () => {
    const approval = { ok: true as const, status: 'approval' as const, id: 'team', code: '123456', expiresAt: 'later', approvers: [] };
    openTeamLink({ id: 'team', name: 'Team' }, { approval });
    expect(takeApproval()).toEqual(approval);
    expect(takeApproval()).toBeNull();
  });
});
