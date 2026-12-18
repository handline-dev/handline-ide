import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, expect, it, vi } from 'vitest';

vi.mock('@handline/app-data', () => ({
  useRead: () => ({ data: undefined }),
  usePending: () => [],
  useWrite: () => ({ mutateAsync: vi.fn(), isPending: false }),
  useDirectory: () => ({ agents: [], people: [], workspaces: [] }),
}));
vi.mock('#src/connection/lost.ts', () => ({ useLost: () => false }));
vi.mock('#src/requests/TurnQuick.tsx', () => ({ ProposalAnswers: () => null }));
vi.mock('#src/tools/TerminalTab.tsx', () => ({ InlinePane: ({ handle }: { handle: string }) => <div data-pane={handle} /> }));
vi.mock('#src/ui/Face.tsx', () => ({ Face: () => null, Name: ({ who }: { who: string }) => <span>{who}</span> }));

const { RunAsk } = await import('#src/chat/RunAsk.tsx');
type P = Parameters<typeof RunAsk>[0]['p'];

const render = async (run: Partial<NonNullable<P['run']>>, state = 'approved') => {
  const el = document.createElement('div');
  document.body.append(el);
  const p = { id: 'p1', kind: 'run', state, run: { command: 'brew install x', cwd: '/w', risks: [], ...run } } as unknown as P;
  await act(async () => createRoot(el).render(<RunAsk p={p} who="a" at="2026-01-01T00:00:00Z" />));
  return [...el.querySelectorAll('button')].map((b) => b.textContent);
};

afterEach(() => {
  document.body.innerHTML = '';
});

it('a running run opens its terminal from the card; an ended one does not', async () => {
  expect(await render({ state: 'running', terminal: '%3' })).toContain('Open terminal');
  expect(await render({ state: 'done', terminal: '%3', exit: 0 })).not.toContain('Open terminal');
});
