import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { RpcError } from '@handline/client';
import type { LastAction } from '@handline/contract';
import { applySeeds } from '#src/seeds.ts';
import { second, setup } from '#src/helpers.ts';

test("a move with stop_sharing is the main person's own, and turns the main computer's Share off once it took over", async (t) => {
  const { daemon, client, net } = setup();
  const other = second(daemon, net, { role: 'owner', person: 'p3' });
  t.after(() => [client, other].forEach((c) => c.close()));
  applySeeds(daemon, 'sharing');
  daemon.admin.lend({ id: 'd-theirs', name: 'Theirs', kind: 'mac', on: true, person: 'p3' });
  daemon.admin.shares.set({ key: 'share', node: 'n-d-theirs' }, 'team', 'p3');
  const approved = true;
  daemon.admin.shares.decide('n-d-theirs', approved, 'p1');
  daemon.admin.nodeUpdate.restartMs = 5;
  await Promise.all([client.start(), other.start()]);
  await client.call('setting.set', { key: 'share', device: 'm-fake', value: 'team', request_id: 'ms-1' });
  const share = async () => (await client.call('settings.list', { device: 'm-fake' })).settings.find((i) => i.key === 'share')!.value;
  const refused = (e: RpcError) => e.data?.gate === 'person';
  await assert.rejects(other.call('device.make_master', { device: 'd-theirs', stop_sharing: true, request_id: 'ms-2' }), refused);
  await assert.rejects(client.call('device.make_master', { device: 'd-theirs', request_id: 'ms-3' }), refused);
  await other.call('device.make_master', { device: 'd-theirs', request_id: 'ms-4' });
  await client.call('device.make_master', { device: 'd-share-mini', stop_sharing: true, request_id: 'ms-5' });
  await assert.rejects(
    client.call('device.make_master', { device: 'd-share-mini', stop_sharing: true, request_id: 'ms-6' }),
    (e: RpcError) => e.data?.gate === 'state',
  );
  await assert.rejects(
    client.call('device.make_master', { device: 'd-share-air', stop_sharing: true, request_id: 'ms-7' }),
    (e: RpcError) => e.data?.gate === 'share',
  );
  assert.equal(await share(), 'team');
  await new Promise((r) => setTimeout(r, 40));
  assert.equal(await share(), 'off');
  const listed = (await client.call('devices.list', {})) as { devices: { id: string; last_action?: LastAction }[] };
  const last = listed.devices.find((d) => d.id === 'd-share-mini')!.last_action!;
  assert.deepEqual([last.state, last.said], ['done', 'Mac mini is the main computer now.']);
});

test("the main computer's Share is turned off unless its person has a shared device of their own to make the main one", async (t) => {
  const { daemon, client, net } = setup();
  const member = second(daemon, net, { role: 'member', person: 'p1' });
  const other = second(daemon, net, { role: 'owner', person: 'p3' });
  t.after(() => [client, member, other].forEach((c) => c.close()));
  daemon.admin.lend({ id: 'd-theirs', name: 'Theirs', kind: 'mac', on: true, person: 'p3' });
  daemon.admin.lend({ id: 'd-mine', name: 'Mine', kind: 'mac', on: true, person: 'p1' });
  daemon.admin.shares.set({ key: 'share', node: 'n-d-theirs' }, 'team', 'p3');
  const approved = true;
  daemon.admin.shares.decide('n-d-theirs', approved, 'p1');
  await Promise.all([client.start(), member.start(), other.start()]);
  const set = (value: 'off' | 'team', request_id: string) =>
    client.call('setting.set', { key: 'share', device: 'm-fake', value, request_id });
  await set('team', 'so-1');
  await set('off', 'so-2');
  await set('team', 'so-3');
  daemon.admin.shares.set({ key: 'share', node: 'n-d-mine' }, 'team', 'p1');
  await assert.rejects(set('off', 'so-4'), (e: RpcError) => e.data?.gate === 'share');
  // Without the owner role their person cannot move the data, so the Share goes off.
  await member.call('setting.set', { key: 'share', device: 'm-fake', value: 'off', request_id: 'so-5' });
  // Another owner with a shared device of their own is refused for the main computer, not for the person.
  await assert.rejects(
    other.call('setting.set', { key: 'share', device: 'm-fake', value: 'off', request_id: 'so-6' }),
    (e: RpcError) => e.data?.gate === 'share',
  );
});
