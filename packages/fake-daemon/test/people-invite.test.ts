import { test, type TestContext } from 'node:test';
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

test('A new link goes to the same person, only for an invite that ran out or got no link; inviting again takes a failed one over', async (t) => {
  const { daemon, client: owner } = setup();
  t.after(() => owner.close());
  await owner.start();
  daemon.pairing.signin.signedIn = true;
  await owner.call('person.rename', { name: 'Alex Park', request_id: 'name' });
  const expired = daemon.people.addInvite('expired', 'member');
  const failed = daemon.people.addInvite('failed', 'member');
  const row = async (key: string) => (await owner.call('people.list', {})).people.find((p) => p.key === key);
  assert.equal((await row(expired))?.join_state, 'expired');
  assert.equal((await row(failed))?.join_state, 'failed');

  const renewed = await owner.call('person.new_link', { person: expired, request_id: 'renew' });
  assert.equal(renewed.person, expired);
  assert.equal((await row(expired))?.invite_link, renewed.link);
  await assert.rejects(owner.call('person.new_link', { person: OWNER, request_id: 'joined' }), { code: 'refused' });

  const again = await owner.call('person.invite', { role: 'owner', request_id: 'again' });
  assert.equal(again.person, failed);
  assert.equal((await row(failed))?.join_state, 'invited');
  assert.equal((await row(failed))?.role, 'owner');
});

test('A renewed invite shows when the new link was made, and failures leave its time alone', async (t) => {
  let now = 1_800_000_000_000;
  const { daemon, client: owner } = setup({ daemon: { now: () => new Date(now) } });
  t.after(() => owner.close());
  await owner.start();
  daemon.pairing.signin.signedIn = true;
  await owner.call('person.rename', { name: 'Alex Park', request_id: 'name' });
  const expired = daemon.people.addInvite('expired', 'member');
  const failed = daemon.people.addInvite('failed', 'member');
  const row = async (key: string) => (await owner.call('people.list', {})).people.find((p) => p.key === key);
  for (const person of [expired, failed]) {
    const before = (await row(person))?.invited_at;
    daemon.pairing.signin.signedIn = false;
    await assert.rejects(owner.call('person.new_link', { person, request_id: `failed-${person}` }), { code: 'refused' });
    assert.equal((await row(person))?.invited_at, before);
    daemon.pairing.signin.signedIn = true;
    now += 10_000;
    await owner.call('person.new_link', { person, request_id: `new-${person}` });
    const made = (await row(person))?.invited_at;
    assert.equal(made, new Date(now).toISOString());
    await assert.rejects(owner.call('person.new_link', { person, request_id: `early-${person}` }), { code: 'refused' });
    assert.equal((await row(person))?.invited_at, made);
  }
});

function joinConnection(daemon: FakeDaemon, options: AcceptOptions) {
  const [client, server] = memoryPair();
  daemon.accept(server, { role: 'anonymous', network: true, door: 'relay', ...options });
  return {
    close: () => client.close(),
    closed: new Promise<void>((resolve) => (client.onclose = resolve)),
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

async function removalFixture(t: TestContext) {
  let now = 1_800_000_000_000;
  const { daemon, net, client: owner } = setup({ daemon: { now: () => new Date(now) } });
  t.after(() => owner.close());
  await owner.start();
  daemon.pairing.signin.signedIn = true;
  await owner.call('person.rename', { name: 'Alex Park', request_id: 'owner-name' });
  const { person } = await owner.call('person.invite', { request_id: 'invite' });
  daemon.people.acceptInvite(person, { email: 'invitee@example.com', provider: 'github' });
  const connect = (door = 'relay') => {
    const connection = joinConnection(daemon, { person, registration: 'invited-device', door });
    t.after(connection.close);
    return connection;
  };
  const join = (node = 'invited-mac') =>
    connect().call<TeamMethods['person.join']['result']>('person.join', {
      name: 'Mina Park',
      device_name: 'Invited Mac',
      kind: 'mac',
      node,
      machine: node,
      request_id: 'join',
    });
  const hello = (token: string, connection = connect()) => connection.call('hello', { client: 'test-device', protocol: PROTOCOL, token });
  const member = second(daemon, net, { role: 'member', person });
  t.after(() => member.close());
  await member.start();
  const pair = async (request: string, params: Record<string, unknown> = {}) => {
    const host = '192.168.1.20';
    const { code } = await member.call('device.pair', { host, request_id: request });
    return connect(host).call<{ device: string; token: string; node: string | null }>('device.redeem', {
      code,
      name: 'Paired device',
      request_id: request,
      ...params,
    });
  };
  return { owner, member, person, connect, join, hello, pair, advance: (ms: number) => (now += ms), seconds: () => Math.floor(now / 1000) };
}

const bareUnpaired = { code: 'refused', gate: 'unpaired', reason: 'not paired' };

function expectUnpaired(hello: Promise<unknown>, fields: Record<string, unknown> = {}) {
  return assert.rejects(hello, (error: Error) => {
    assert.equal(error.message, 'refused');
    assert.deepEqual({ ...error }, { ...bareUnpaired, ...fields });
    return true;
  });
}

test('device.revoke attributes the refused hello to the remover until the record expires', async (t) => {
  const { owner, join, hello, advance, seconds } = await removalFixture(t);
  const { device, token } = await join();
  await hello(token);
  await owner.call('device.revoke', { device, request_id: 'revoke' });
  const at = seconds();
  await owner.call('person.rename', { name: 'Alex Rivera', request_id: 'rename' });
  await expectUnpaired(hello(token), { removed: true, by: 'Alex Park', at });
  await expectUnpaired(hello('unknown'));
  advance(30 * 24 * 60 * 60 * 1000);
  await expectUnpaired(hello(token));
});

test('person.remove revokes every pairing and outstanding code of the removed member', async (t) => {
  const { owner, member, person, connect, join, hello, seconds } = await removalFixture(t);
  const first = await join();
  const second = await join('another-mac');
  const host = '192.168.1.20';
  const { code } = await member.call('device.pair', { host, request_id: 'unused-code' });
  await Promise.all([hello(first.token), hello(second.token)]);
  await owner.call('person.remove', { person, request_id: 'remove' });
  for (const token of [first.token, second.token]) await expectUnpaired(hello(token), { removed: true, by: 'Alex Park', at: seconds() });
  assert.equal(
    (await owner.call('devices.list', {})).devices.some((device) => device.person === person),
    false,
  );
  await assert.rejects(connect(host).call('device.redeem', { code, name: 'Extra device', request_id: 'redeem' }), { gate: 'pairing_code' });
});

test('replacement, re-pairing and self-revocation only give a bare refusal for their old tokens', async (t) => {
  const { owner, connect, join, hello, seconds } = await removalFixture(t);
  const first = await join();
  const replacement = await join();
  await expectUnpaired(hello(first.token));
  await owner.call('device.revoke', { device: replacement.device, request_id: 'revoke' });
  await expectUnpaired(hello(replacement.token), { removed: true, by: 'Alex Park', at: seconds() });
  const pairedAgain = await join();
  await expectUnpaired(hello(replacement.token));
  const member = connect();
  await hello(pairedAgain.token, member);
  await member.call('device.revoke', { device: pairedAgain.device, request_id: 'revoke-self' });
  await expectUnpaired(hello(pairedAgain.token));
});

test('a join again with the same registration is refused once its device has said hello', async (t) => {
  const { join, hello } = await removalFixture(t);
  const first = await join();
  await hello(first.token);
  await assert.rejects(join(), { code: 'refused', gate: 'approval', reason: /This device has joined already/ });
});

test('a member pairing by code clears a removed device it replaces', async (t) => {
  const { owner, pair, hello, seconds } = await removalFixture(t);
  const first = await pair('first-code');
  await owner.call('device.revoke', { device: first.device, request_id: 'revoke' });
  await expectUnpaired(hello(first.token), { removed: true, by: 'Alex Park', at: seconds() });
  const next = await pair('next-code', { replaces: first.device });
  await expectUnpaired(hello(first.token));
  await hello(next.token);
  const replacement = await pair('replacement-code', { replaces: next.device });
  await expectUnpaired(hello(next.token));
  await hello(replacement.token);
});

test('a code pairing clears a prior Mac removal by machine identity, even with a new node', async (t) => {
  const { owner, pair, hello, connect, seconds } = await removalFixture(t);
  const first = await pair('first-code', { kind: 'mac', node: 'old-node', machine: 'same-mac' });
  await owner.call('device.revoke', { device: first.device, request_id: 'revoke' });
  await pair('other-code', { kind: 'mac', node: 'old-node', machine: 'different-mac' });
  await expectUnpaired(hello(first.token), { removed: true, by: 'Alex Park', at: seconds() });
  const next = await pair('new-code', { kind: 'mac', node: 'new-node', machine: 'same-mac' });
  await expectUnpaired(hello(first.token));
  const previous = connect();
  await hello(next.token, previous);
  const rotated = await pair('rotate-code', { kind: 'mac', node: 'new-home', machine: 'same-mac' });
  assert.equal(rotated.device, next.device);
  assert.equal(rotated.node, next.node);
  await previous.closed;
  await expectUnpaired(hello(next.token));
  await hello(rotated.token);
});

test('a code pairing retains a different Mac’s removal even when their previous relay registrations matched', async (t) => {
  const { owner, join, pair, hello, seconds } = await removalFixture(t);
  const removed = await join();
  const active = await join('another-mac');
  await owner.call('device.revoke', { device: removed.device, request_id: 'revoke' });
  const rotated = await pair('rotate-code', { kind: 'mac', node: 'new-home', machine: 'another-mac' });
  assert.equal(rotated.device, active.device);
  await expectUnpaired(hello(removed.token), { removed: true, by: 'Alex Park', at: seconds() });
});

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
    assert.equal(row.invited_at, null);
    assert.equal(row.invited_until, null);
    assert.deepEqual(row.look, { head: 'hood', top: 'teal', bottom: 'navy', kind: 'jacket' });
    assert.deepEqual(row.account, account);
    const devices = (await owner.call('devices.list', {})).devices.filter((device) => device.person === person);
    assert.deepEqual(
      devices.map(({ id }) => id),
      [second.device],
    );
    if (kind === 'mac') {
      await assert.rejects(connect().call('person.join', { ...params, node: 'other-node', machine: 'other-machine' }), {
        gate: 'approval',
      });
      assert.equal(daemon.pairing.knows(second.token), true);
    }
  });
}
