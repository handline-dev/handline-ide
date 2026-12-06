import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type Event, type RpcError, type ScreenNotice } from '@handline/client';
import { applySeeds } from '#src/seeds.ts';
import { second, setup, until } from '#src/helpers.ts';

test('screen.close is refused while another person holds it; else its watchers are told it ended and it leaves the view', async () => {
  const { daemon, net, client } = setup();
  applySeeds(daemon, 'screen-view');
  const ARCH = daemon.screens.busy!.agent; // the seed's agent with a browser and a device open
  const other = second(daemon, net, { name: 'ipad' });
  await Promise.all([client.start(), other.start()]);
  const ended: ScreenNotice[] = [];
  client.screen.add((n) => n.kind === 'screen_ended' && ended.push(n));
  const seen: Event[] = [];
  client.onEvent((e) => seen.push(e));
  await client.subscribe(['agents']);
  await client.call('screen.attach', { agent: ARCH, source: 'browser' });
  await other.call('screen.take', { agent: ARCH, source: 'browser', request_id: 'sc-1' });
  await assert.rejects(
    client.call('screen.close', { agent: ARCH, source: 'browser', request_id: 'sc-2' }),
    (e: RpcError) => e.code === 'refused' && (e.data as { gate?: string }).gate === 'input_holder',
  );
  await other.call('screen.give_back', { agent: ARCH, source: 'browser', request_id: 'sc-3' });
  const r = (await client.call('screen.close', { agent: ARCH, source: 'browser', request_id: 'sc-4' })) as {
    accepted: boolean;
    said: string;
  };
  assert.equal(r.said, `closed ${ARCH}'s browser`);
  await until(() => ended.length === 1, 'screen_ended');
  await until(() => seen.some((e) => e.type === 'agent.changed' && e.agent === ARCH), 'agent.changed');
  const changed = seen.find((e) => e.type === 'agent.changed' && e.agent === ARCH)!.data as { screens: { source: string }[] };
  assert.deepEqual(
    changed.screens.map((x) => x.source),
    ['sim', 'window'],
  );
  const again = (await client.call('screen.close', { agent: ARCH, source: 'window', request_id: 'sc-5' })) as { accepted: boolean };
  assert.equal(again.accepted, true);
  client.close();
  other.close();
});
