import { test } from 'node:test';
import { type Event } from '@handline/client';
import { applySeeds } from '#src/seeds.ts';
import { setup, until } from '#src/helpers.ts';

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
