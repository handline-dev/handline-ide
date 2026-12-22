import { test } from 'node:test';
import assert from 'node:assert/strict';
import { memoryPair } from '@handline/client';
import { PROTOCOL, type TeamMethods } from '@handline/contract';
import type { AcceptOptions } from '#src/conn.ts';
import type { FakeDaemon } from '#src/daemon.ts';
import { second, setup } from '#src/helpers.ts';
import { OWNER } from '#src/names.ts';

test('People shows invite acceptance before the first device joins and restricts links and accounts', async (t) => {
  const { daemon, net, client: owner } = setup();
  const memberKey = daemon.people.add({ display_name: 'Mina Lee', role: 'member' });
  const member = second(daemon, net, { role: 'member', person: memberKey });
  t.after(() => {
    owner.close();
    member.close();
  });
  await Promise.all([owner.start(), member.start()]);
  daemon.pairing.signin.signedIn = true;
  await owner.call('person.rename', { name: 'Alex Park', request_id: 'name' });

  const invite = () => owner.call('person.invite', { request_id: 'invite' });
  const first = await invite();
  const replay = await invite();
  assert.equal(replay.person, first.person);
  assert.notEqual(replay.link, first.link);
  const row = async (client: typeof owner, key = first.person) =>
    (await client.call('people.list', {})).people.find((person) => person.key === key);
  assert.equal((await row(owner, OWNER))?.join_state, 'joined');
  assert.equal((await row(owner, memberKey))?.join_state, 'joined');
  const pending = await row(owner);
  assert.equal(pending?.join_state, 'invited');
  assert.equal(pending.invite_link, replay.link);
  assert.equal((await row(member))?.invite_link, undefined);

  const told: string[] = [];
  owner.onEvent((event) => told.push(event.type));
  await owner.subscribe(['people']);
  const account = { email: 'invitee@example.com', provider: 'github' as const };
  daemon.people.acceptInvite(first.person, account, '  Mina\tPark  ');
  const accepted = await row(owner);
  assert.deepEqual(told, ['people.changed']);
  assert.equal(accepted?.join_state, 'accepted');
  assert.equal(accepted.display_name, 'Mina Park');
  assert.equal(accepted.handle, 'mina-park');
  assert.equal(accepted.invited_at, pending.invited_at);
  assert.equal(accepted.invited_until, pending.invited_until);
  assert.equal(accepted.invite_link, undefined);
  assert.deepEqual(accepted.account, account);
  const seenByMember = await row(member);
  assert.equal(seenByMember?.join_state, 'accepted');
  assert.equal(seenByMember.display_name, 'Mina Park');
  assert.equal(seenByMember.handle, 'mina-park');
  assert.equal(seenByMember.invite_link, undefined);
  assert.equal(seenByMember.account, undefined);
  const invitee = second(daemon, net, { role: 'member', person: first.person });
  t.after(() => invitee.close());
  await invitee.start();
  assert.deepEqual((await row(invitee))?.account, account);
  await assert.rejects(invite(), {
    code: 'refused',
    data: { code: 'refused', gate: 'invite', reason: 'this invite has already been accepted or cancelled' },
  });

  await owner.call('person.remove', { person: first.person, request_id: 'cancel' });
  const removed = await row(owner);
  assert.equal(removed?.removed, true);
  assert.equal(removed.join_state, undefined);
  assert.equal(removed.account, undefined);
  assert.equal(removed.invite_link, undefined);
});

function joinConnection(daemon: FakeDaemon, options: AcceptOptions) {
  const [client, server] = memoryPair();
  daemon.accept(server, { role: 'anonymous', network: true, door: 'relay', ...options });
  return {
    close: () => client.close(),
    call: <Result>(method: string, params: Record<string, unknown>) =>
      new Promise<Result>((resolve, reject) => {
        client.onmessage = (wire) => {
          const { result, error } = JSON.parse(wire) as { result: Result; error?: { message: string; data: object } };
          if (error) reject(Object.assign(new Error(error.message), error.data));
          else resolve(result);
        };
        client.send(JSON.stringify({ jsonrpc: '2.0', id: 1, method, params }));
      }),
  };
}

for (const { kind, providerName, name, displayName, handle } of [
  { kind: 'ios', name: '김민아', displayName: '김민아', handle: 'mina-k' },
  { kind: 'ios', providerName: 'Mina Park', name: 'Robin', displayName: 'Robin', handle: 'robin' },
  { kind: 'ios', providerName: 'Mina Park', name: 'Mina-Park', displayName: 'Mina-Park', handle: 'mina-park' },
  { kind: 'mac', providerName: 'Mina Park', name: 'Robin', displayName: 'Mina Park', handle: 'mina-park' },
]) {
  test(`invited relay ${kind} joins as ${displayName} and can retry with the same request ID`, async (t) => {
    const { daemon, client: owner } = setup();
    t.after(() => owner.close());
    await owner.start();
    daemon.pairing.signin.signedIn = true;
    await owner.call('person.rename', { name: 'Alex Park', request_id: 'name' });
    const { person } = await owner.call('person.invite', { request_id: 'invite' });
    const account = { email: 'mina.k@example.com', provider: 'github' as const };
    daemon.people.acceptInvite(person, account, providerName);
    const readPerson = async () => (await owner.call('people.list', {})).people.find(({ key }) => key === person);
    const accepted = await readPerson();
    assert.equal(accepted?.join_state, 'accepted');
    assert.equal(accepted.display_name, providerName ?? '');
    assert.equal(accepted.handle, providerName ? 'mina-park' : null);

    const connect = (options: AcceptOptions = {}) => {
      const connection = joinConnection(daemon, { person, registration: 'first-device', ...options });
      t.after(connection.close);
      return connection;
    };
    const params = {
      name,
      look: 'hood/teal/navy/jacket',
      device_name: 'First device',
      kind,
      ...(kind === 'mac' && { node: 'first-node', machine: 'first-machine' }),
      request_id: 'join',
    };
    type Joined = TeamMethods['person.join']['result'];
    const initial = connect();
    await assert.rejects(connect({ door: 'lan' }).call('person.join', params), { gate: 'unpaired' });
    await assert.rejects(connect({ registration: undefined }).call('person.join', params), { gate: 'invite' });
    await assert.rejects(initial.call('people.list', {}), { gate: 'unpaired' });
    if (kind === 'ios' && providerName) {
      await assert.rejects(initial.call('person.join', { ...params, name: 'Two\nLines' }), { field: 'name' });
      assert.deepEqual(await readPerson(), accepted);
    }
    await assert.rejects(initial.call('person.join', { ...params, look: 'invalid' }), { field: 'look' });
    const first = await initial.call<Joined>('person.join', params);
    assert.equal(first.accepted, true);
    assert.equal(first.person, person);
    assert.equal(first.handle, handle);
    assert.equal(first.node, kind === 'mac' ? 'first-node' : null);
    assert.equal(first.relay.device, 'first-device');
    const later = connect({ registration: 'next-device' });
    await assert.rejects(later.call('person.join', params), {
      gate: 'approval',
      message: 'This account already has a device here. Approve this one from it, or add it with a pairing code from it.',
    });

    if (kind === 'mac') {
      await assert.rejects(connect().call('person.join', { ...params, machine: 'other-machine' }), { gate: 'already_joined' });
    }
    const retry = connect();
    const second = await retry.call<Joined>('person.join', { ...params, name: 'Different', look: 'invalid' });
    assert.equal(second.handle, first.handle);
    assert.equal(second.device === first.device, kind === 'mac');
    assert.notEqual(second.token, first.token);
    const hello = { client: 'test-device', protocol: PROTOCOL, token: first.token };
    await assert.rejects(initial.call('hello', hello), { gate: 'unpaired' });
    const paired = await retry.call<{ caller: { device: string; key: string } }>('hello', { ...hello, token: second.token });
    assert.equal(paired.caller.device, second.device);
    assert.equal(paired.caller.key, person);
    const row = await readPerson();
    assert.equal(row?.join_state, 'joined');
    assert.equal(row.display_name, displayName);
    assert.equal(row.invited_at, accepted.invited_at);
    assert.equal(row.invited_until, null);
    assert.deepEqual(row.look, { head: 'hood', top: 'teal', bottom: 'navy', kind: 'jacket' });
    assert.deepEqual(row.account, account);
    const devices = (await owner.call('devices.list', {})).devices.filter((device) => device.person === person);
    assert.deepEqual(
      devices.map(({ id }) => id),
      [second.device],
    );
    if (kind === 'mac') {
      const another = await connect().call<Joined>('person.join', { ...params, node: 'other-node', machine: 'other-machine' });
      assert.notEqual(another.device, second.device);
      assert.equal(daemon.pairing.knows(second.token), true);
    }
  });
}
