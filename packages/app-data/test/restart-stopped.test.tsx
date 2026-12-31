import { act } from 'react';
import { afterEach, expect, test } from 'vitest';
import { RpcError } from '@handline/client';
import { useRestartStopped, type NotRestarted } from '#src/restart-stopped.ts';
import { mount, openStore, probe, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

test('each agent is restarted once, those refused are told together, and again asks only them', async () => {
  const asked: string[] = [];
  const told: NotRestarted[] = [];
  const started: string[][] = [];
  const client = stubClient((method, params) => {
    if (method !== 'session.restart') return {};
    const { agent } = params as { agent: string };
    asked.push(agent);
    if (agent !== 'one') throw new RpcError('refused', 'refused', { gate: 'device', reason: 'That device is offline.' });
    return { message: 'Started.' };
  });
  const h = probe(() =>
    useRestartStopped(
      (x) => told.push(x),
      (agents) => started.push(agents),
    ),
  );
  await mount(await openStore(client), h.node);
  act(() => h.get().run(['one', 'two', 'three']));
  await until(() => told.length === 1, 'the refusals');
  expect(told[0].asked).toBe(3);
  expect(told[0].failed.map((x) => x.agent)).toEqual(['two', 'three']);
  act(() => told[0].again());
  await until(() => told.length === 2, 'the second refusals');
  expect(asked).toEqual(['one', 'two', 'three', 'two', 'three']);
  expect(told[1].asked).toBe(2);
  expect(started).toEqual([['one']]);
  expect(h.get().busy('two')).toBe(false);
});
