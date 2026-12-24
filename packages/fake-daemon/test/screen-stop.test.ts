import { test } from 'node:test';
import { type Event } from '@handline/client';
import { applySeeds } from '#src/seeds.ts';
import { second, setup, until } from '#src/helpers.ts';

test('screen.stop puts the stop time on the agent view row of the source, and its undo takes it off', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'screen-view');
  const ARCH = daemon.screens.busy!.agent;
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => seen.push(e));
  await client.subscribe(['agents']);
  const sim = () =>
    (
      [...seen].reverse().find((e) => e.type === 'agent.changed' && e.agent === ARCH)?.data as {
        screens: { source: string; stopped?: string }[];
      }
    )?.screens.find((x) => x.source === 'sim');
  await client.call('screen.stop', { agent: ARCH, source: 'sim', request_id: 'st-1' });
  await until(() => typeof sim()?.stopped === 'string', 'the stop in the view');
  await client.call('screen.stop', { agent: ARCH, source: 'sim', undo: true, request_id: 'st-2' });
  await until(() => sim() !== undefined && sim()!.stopped === undefined, 'the stop gone from the view');
  client.close();
});

test('screen.need, called as the agent, marks what the agent waits for on its own view row of the source', async () => {
  const { daemon, net, client } = setup();
  applySeeds(daemon, 'screen-view');
  const ARCH = daemon.screens.busy!.agent;
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => seen.push(e));
  await client.subscribe(['agents']);
  const agent = second(daemon, net, { role: 'agent', name: ARCH });
  await agent.start();
  await agent.call('screen.need', { source: 'sim', for: 'GitHub', request_id: 'nd-1' });
  await until(
    () =>
      (
        [...seen].reverse().find((e) => e.type === 'agent.changed' && e.agent === ARCH)?.data as {
          screens: { source: string; needs?: string; needs_for?: string }[];
        }
      )?.screens.find((x) => x.source === 'sim')?.needs_for === 'GitHub',
    'the need in the view',
  );
  agent.close();
  client.close();
});
