import type * as AppData from '@handline/app-data';
import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { expect, it, vi } from 'vitest';
import type { ReactNode } from 'react';
import type { Away } from '#src/town/joined.tsx';

const agents = [
  { key: 'a', name: 'a', workspace: 'w', state: 'idle', status: null, task: null, doing: null },
  { key: 'a-2', name: 'a-2', workspace: '', state: 'running', status: null, task: { id: 7 }, doing: null, hired_from: 'a' },
];

// One joined cluster with an agent at rest and its temp at work, read as app-data gives them: useAgents leaves the temps out.
vi.mock('#src/connection/clusters.tsx', async (real) => ({
  ...(await real<object>()),
  Across: ({ hook, children }: { hook: () => unknown; children: (all: { data: unknown }[]) => ReactNode }) => children([{ data: hook() }]),
  useCluster: () => 'c1',
  useClusterName: () => null,
  useJoined: () => [{ id: 'c1', name: 'Studio' }],
  useOnline: () => true,
}));
vi.mock('@handline/app-data', async (real) => ({
  ...(await real<typeof AppData>()),
  useRead: (method: string) => ({
    data: method === 'agents.list' ? { agents } : { workspaces: [{ key: 'w', name: 'core', lead: null }] },
  }),
  useAgents: () => ({ data: { agents: agents.filter((a) => !a.hired_from) } }),
  useRequests: () => ({ turn: [], workspaces: {} }),
}));

const { JoinedTowns } = await import('#src/town/joined.tsx');

it("shows a joined cluster's temps at work, and their agent working with them", async () => {
  let away: Away[] = [];
  const root = createRoot(document.createElement('div'));
  await act(() => root.render(<JoinedTowns now={0} onChange={(a) => void (away = a)} />));
  const [a] = away[0].houses[0].people;
  expect([a.activity, a.helpers?.map((h) => h.key), away[0].houses[0].working]).toEqual(['working', ['@c1/a-2'], 1]);
  act(() => root.unmount());
});
