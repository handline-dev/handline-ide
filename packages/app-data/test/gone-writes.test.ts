import { QueryClient } from '@tanstack/react-query';
import { describe, expect, it } from 'vitest';
import { qk } from '#src/reads.ts';
import { writes } from '#src/writes.ts';

const D = 'd1';
const run = (method: 'agent.retire' | 'workspace.delete', params: object) => {
  const qc = new QueryClient();
  qc.setQueryData(qk.agents(D), {
    agents: [
      { key: 'a', workspace: 'w' },
      { key: 'b', workspace: 'w' },
      { key: 'c', workspace: 'x' },
    ],
  });
  qc.setQueryData(qk.resource(D, 'workspaces.list'), { workspaces: [{ key: 'w' }, { key: 'x' }] });
  writes[method].reconcile?.({ qc, d: D, me: 'me', author: 'me', now: '', row: -1 }, params as never, { accepted: true } as never);
  const keys = (k: readonly unknown[], name: string) => qc.getQueryData<Record<string, { key: string }[]>>(k)![name].map((x) => x.key);
  return { agents: keys(qk.agents(D), 'agents'), workspaces: keys(qk.resource(D, 'workspaces.list'), 'workspaces') };
};

describe('a delete the daemon answered, before its events', () => {
  it('takes the agent off the list', () => {
    expect(run('agent.retire', { agent: 'a' })).toEqual({ agents: ['b', 'c'], workspaces: ['w', 'x'] });
  });
  it('takes the workspace and its agents off', () => {
    expect(run('workspace.delete', { workspace: 'w' })).toEqual({ agents: ['c'], workspaces: ['x'] });
  });
});
