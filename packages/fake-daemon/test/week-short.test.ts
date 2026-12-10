import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup } from '#src/helpers.ts';

test("alpha's week runs out before its reset at its pace, and the accounts together do only once alpha's budget outweighs the rest", async () => {
  const { client } = setup();
  await client.start();
  const { accounts } = await client.call('accounts.list', {});
  const alpha = accounts.find((a) => a.name === 'alpha');
  assert.equal(alpha?.weekly?.outlook, 'short');
  assert.equal(alpha?.five_hour?.outlook, 'ok');
  assert.equal((await client.call('daemon.status', {})).week_short, false);
  await client.call('setting.set', { account: 'alpha', key: 'plan_fee', value: 5000, request_id: 'f1' });
  assert.equal((await client.call('daemon.status', {})).week_short, true);
  client.close();
});
