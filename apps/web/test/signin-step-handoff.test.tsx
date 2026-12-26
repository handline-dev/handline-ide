import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, describe, expect, it, vi } from 'vitest';

const look = vi.fn(async () => ({ ok: true, email: 'ben@example.com', team: 'Crimson Shore' }));
const wait = vi.fn(() => new Promise(() => {}));
const cancel = vi.fn(async () => ({ ok: true }));
vi.mock('#src/shell.ts', () => ({
  shell: () => ({ accountHandoffLook: look, accountWaitForApproval: wait, accountCancelApproval: cancel }),
}));
import { goStep, openTeamLink, pickPath, resetFirstRunForTest } from '#src/onboarding/data/firstRun.ts';
import { SignInStep } from '#src/onboarding/SignInStep.tsx';

afterEach(() => resetFirstRunForTest());

describe('SignInStep', () => {
  it('looks at the link code when the first run is open and a team link arrives', async () => {
    pickPath('own', { permissions: false });
    goStep('welcome');
    openTeamLink({ id: 't', name: 'Crimson Shore' });
    const el = document.createElement('div');
    document.body.append(el);
    const root = createRoot(el);
    await act(async () => root.render(<SignInStep next={() => {}} />));
    expect(look).toHaveBeenCalledWith('t');
    act(() => root.unmount());
  });
  it('shows a transferred approval without asking to join again', async () => {
    openTeamLink(
      { id: 't', name: 'Team' },
      {
        approval: {
          ok: true,
          status: 'approval',
          id: 't',
          code: '123456',
          expiresAt: 'later',
          approvers: [{ name: 'Mac', kind: 'device' }],
        },
      },
    );
    const el = document.createElement('div');
    document.body.append(el);
    const root = createRoot(el);
    await act(async () => root.render(<SignInStep next={() => {}} />));
    expect(el.textContent).toContain('123 456');
    expect(wait).toHaveBeenCalled();
    act(() => root.unmount());
  });
});
