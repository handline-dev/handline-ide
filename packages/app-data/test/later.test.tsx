import { act } from 'react';
import { afterEach, describe, expect, it } from 'vitest';
import { DEFAULT_NAV } from '@handline/app-core/shared';
import { useRead, useWrite } from '#src/index.ts';
import { mount, openStore, probe, refuse, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

describe('later', () => {
  it('a row put off leaves the turn at once, and comes back when the daemon refuses', async () => {
    const row = { source: 'task', id: '7', need: 'decision', workspace: 'w' };
    const counts = { turn: 1, new: 0, by: { approval: 0, decision: 1, question: 0, permission: 0, proposal: 0 }, workspaces: { w: 1 } };
    const stub = stubClient(async (m) => {
      if (m === 'requests.view') return { turn: [row], later: [], alerts: [], decided: [], counts };
      if (m === 'prefs.get') return { nav: DEFAULT_NAV };
      await new Promise((r) => setTimeout(r, 30));
      throw refuse('no');
    });
    const v = probe(() => ({ view: useRead('requests.view', { decided_limit: 10 }), set: useWrite('prefs.set') }));
    await mount(openStore(stub), v.node);
    const turn = () =>
      v
        .get()
        .view.data?.turn.map((r) => r.id)
        .join();
    await until(() => turn() === '7', 'the row');
    act(() => v.get().set.mutate({ changes: { nav: { later: { 'task:7': { until: '2999-01-01T09:00:00.000Z' } } } } }));
    await until(() => turn() === '' && v.get().view.data?.later.length === 1, 'put off at once');
    expect(v.get().view.data?.counts.workspaces).toEqual({});
    await until(() => turn() === '7', 'back after the refusal');
  });
});
