import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { describe, expect, it, vi } from 'vitest';

vi.mock('#src/install/install.tsx', () => ({
  useMissing: () => 'brew install gh',
  InstallButton: ({ tool, children }: { tool: string; children: string }) => <button data-install={tool}>{children}</button>,
  Installing: ({ fallback }: { fallback?: string }) => <span>{fallback}</span>,
}));
vi.mock('#src/connection/PlaceWord.tsx', () => ({ useMachines: () => ({ self: (id: string) => id === 'me', name: (id: string) => id }) }));
vi.mock('@handline/app-react', async (real) => ({ ...(await real<object>()), useMe: () => 'p' }));
vi.mock('@handline/app-data', () => ({
  useGithub: () => ({ data: { connections: [], login: undefined } }),
  useRead: () => ({
    data: {
      nodes: [
        { id: 'me', name: 'mac', person: 'p' },
        { id: 'other', name: 'Air', person: 'p' },
      ],
    },
  }),
  useWrite: () => ({ mutateAsync: vi.fn(), isPending: false }),
}));
vi.mock('#src/settings/data/devices.ts', () => ({ useAlone: () => false }));
vi.mock('#src/usage/LoginSteps.tsx', () => ({ useGithubSteps: () => vi.fn() }));
import { YourGithub } from '#src/usage/GithubAccount.tsx';

describe('Account > Where agents push code', () => {
  it('offers Install gh in place of Sign in on this Mac only, while gh is missing', async () => {
    const el = document.createElement('div');
    document.body.append(el);
    await act(async () => createRoot(el).render(<YourGithub />));
    const rows = [...el.querySelectorAll('li')];
    expect(rows[0].textContent).toContain('Install gh');
    expect(rows[0].textContent).not.toContain('Sign in');
    expect(rows[1].textContent).toContain('Sign in');
  });
});
