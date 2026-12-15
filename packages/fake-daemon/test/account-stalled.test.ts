import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup } from '#src/helpers.ts';

const stalledOf = (daemon: ReturnType<typeof setup>['daemon'], name: string) =>
  daemon.accounts.list().accounts.find((a) => a.name === name)?.stalled;

test('a stalled account is listed with its reason, and another is not', async () => {
  const { client, daemon } = setup();
  daemon.accounts.stall('beta', { reason: 'login expired', error: 'authentication_failed' });
  await client.start();
  assert.equal(stalledOf(daemon, 'beta')?.reason, 'login expired');
  assert.equal(stalledOf(daemon, 'alpha'), undefined);
  client.close();
});
