import { QueryClient } from '@tanstack/react-query';
import { expect, it } from 'vitest';
import { keyOf } from '#src/reads.ts';
import { patches } from '#src/writes.ts';

const D = 'd1';

it('a mode change shows at once on the agent row of that name only', () => {
  const qc = new QueryClient();
  const key = keyOf(D, 'secrets.list', { agent: 'a1' });
  qc.setQueryData(key, {
    secrets: [
      { name: 'TOKEN', scope: 'agent', runs_only: false },
      { name: 'TOKEN', scope: 'workspace', runs_only: false },
      { name: 'OTHER', scope: 'agent', runs_only: false },
    ],
  });
  patches['secret.mode'].patch?.({ qc, d: D, me: 'me', author: 'me', now: '', row: -1 }, {
    agent: 'a1',
    name: 'TOKEN',
    runs_only: true,
  } as never);
  const rows = (qc.getQueryData(key) as { secrets: { runs_only: boolean }[] }).secrets.map((s) => s.runs_only);
  expect(rows).toEqual([true, false, false]);
});

it('a mode change on a workspace shows at once on its workspace row only', () => {
  const qc = new QueryClient();
  const key = keyOf(D, 'secrets.list', { workspace: 'w1' });
  qc.setQueryData(key, {
    secrets: [
      { name: 'TOKEN', scope: 'workspace', runs_only: false },
      { name: 'TOKEN', scope: 'cluster', runs_only: false },
    ],
  });
  patches['secret.mode'].patch?.({ qc, d: D, me: 'me', author: 'me', now: '', row: -1 }, {
    workspace: 'w1',
    name: 'TOKEN',
    runs_only: true,
  } as never);
  const rows = (qc.getQueryData(key) as { secrets: { runs_only: boolean }[] }).secrets.map((s) => s.runs_only);
  expect(rows).toEqual([true, false]);
});
