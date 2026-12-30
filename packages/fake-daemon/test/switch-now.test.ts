import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';

const agent = 'handline.architect'; // local-ref-ok

async function seeded(seed: string) {
  const { daemon, client } = setup();
  applySeeds(daemon, seed);
  await client.start();
  const view = async () => (await client.call('agents.list', {})).agents.find((x) => x.key === agent)!;
  const go = (account?: string) =>
    client.call('agent.switch_now', { agent, ...(account ? { account } : {}), request_id: `${seed}-${account ?? ''}` });
  return { client, view, go };
}

test('a wait at a limit switches only to the accounts it lists, the first of them when none is named', async () => {
  for (const [seed, to] of [['switch-waiting'], ['limit-room'], ['limit-rooms'], ['switch-offer'], ['limit-rooms', 'delta']]) {
    const s = await seeded(seed);
    await s.go(to);
    assert.equal((await s.view()).account_switch?.to, to ?? 'beta', seed);
    assert.equal((await s.view()).limit_wait, undefined, seed);
    s.client.close();
  }
  for (const seed of ['limit-other-tool', 'limit-nothing', 'limit-pinned', 'limit-room', 'switch-saving']) {
    const s = await seeded(seed);
    for (const account of [undefined, 'alpha', 'gamma', 'omega']) {
      if (seed === 'limit-room' && !account) continue;
      await assert.rejects(s.go(account), (e: { gate?: string }) => e.gate === 'state', `${seed} ${account}`);
    }
    s.client.close();
  }
});
