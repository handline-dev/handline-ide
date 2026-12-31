import { useQueryClient } from '@tanstack/react-query';
import { act } from 'react';
import { afterEach, expect, it } from 'vitest';
import { setup } from '@handline/fake-daemon/helpers';
import { Store } from '@handline/app-core/shared';
import { qk, useDirectory, useDirectoryReady } from '#src/index.ts';
import { DAEMON, mount, probe, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

it('the names are ready once read, and stay so when a later read of them fails', async () => {
  const { client, daemon } = setup();
  const release = daemon.knobs.hold('agents.list');
  const store = new Store(client);
  await store.start();
  const v = probe(() => ({ ready: useDirectoryReady(), people: useDirectory().people, qc: useQueryClient() }));
  await mount(store, v.node);
  await until(() => v.get().people.length > 0, 'the people');
  expect(v.get().ready).toBe(false);
  act(release);
  await until(() => v.get().ready, 'the agents');
  daemon.knobs.refuse({ method: 'agents.list', gate: 'state', reason: 'no' });
  const { qc } = v.get();
  await act(() => qc.refetchQueries({ queryKey: qk.agents(DAEMON) }));
  expect(qc.getQueriesData({ queryKey: qk.agents(DAEMON) })).not.toEqual([]);
  expect(qc.getQueryState(qk.agents(DAEMON))?.status).toBe('error');
  expect(v.get().ready).toBe(true);
});
