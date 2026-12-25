import assert from 'node:assert/strict';
import { createHash, randomBytes } from 'node:crypto';
import { test } from 'node:test';
import { memoryPair } from '@handline/client';
import { PROTOCOL, type DevicesMethods, type Event } from '@handline/contract';
import type { FakeDaemon } from '#src/daemon.ts';
import { second, setup, until } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';

function applicant(daemon: FakeDaemon, options: { person?: string; approvalKey?: string } = {}) {
  const [client, server] = memoryPair();
  daemon.accept(server, { role: 'anonymous', network: true, door: 'relay', ...options });
  let serial = 0;
  type Reply = { id: number; result: unknown; error?: { message: string; data: Record<string, unknown> } };
  const calls = new Map<number, (packet: Reply) => void>();
  client.onmessage = (wire) => {
    const packet = JSON.parse(wire) as Reply;
    calls.get(packet.id)?.(packet);
    calls.delete(packet.id);
  };
  return {
    close: () => client.close(),
    call: (method: string, params: Record<string, unknown>) =>
      new Promise<unknown>((resolve, reject) => {
        const id = ++serial;
        calls.set(id, ({ result, error }) => {
          if (error) reject(Object.assign(new Error(error.message), error.data));
          else resolve(result);
        });
        client.send(JSON.stringify({ jsonrpc: '2.0', id, method, params }));
      }),
  };
}

async function begin(newcomer: ReturnType<typeof applicant>, node = 'new-mac', name = 'New Mac') {
  const nonce = randomBytes(32);
  const commitment = createHash('sha256').update(nonce).digest('base64url');
  const begun = (await newcomer.call('device.ask', {
    name,
    node,
    commitment,
    request_id: 'ask',
  })) as DevicesMethods['device.ask']['result'];
  return { begun, nonce };
}

test('fake Mac approval lists the member’s paired iPhone and requires an approver', async (t) => {
  const { daemon, net } = setup();
  const person = daemon.people.add({ display_name: 'Test Member', role: 'member' });
  const newcomer = applicant(daemon, { person });
  const member = second(daemon, net, { role: 'member', person });
  t.after(() => newcomer.close());
  t.after(() => member.close());
  await assert.rejects(begin(newcomer), { gate: 'device_ask' });

  const { device } = daemon.pairing.redeem({ code: daemon.issueCode(), name: 'Member iPhone', kind: 'ios' }, 'relay', {
    at: daemon.iso(),
    approval: { person, role: 'member' },
  });
  daemon.admin.join(device);

  const { begun, nonce } = await begin(newcomer);
  assert.deepEqual(begun.approvers, [{ name: 'Member iPhone', kind: 'ios' }]);
  await member.start();
  await newcomer.call('device.ask_reveal', {
    ask: begun.ask,
    challenge: begun.challenge,
    nonce: nonce.toString('base64url'),
    request_id: 'reveal',
  });
  assert.equal((await member.call('device.asks', {})).asks[0]?.email, 'testmember@example.com');
});

test('fake Mac approval recovers an unused pairing and expires the first token', async (t) => {
  const { daemon, client: owner } = setup();
  const approvalKey = randomBytes(32).toString('base64url');
  const connect = (key = approvalKey) => {
    const newcomer = applicant(daemon, { approvalKey: key });
    t.after(() => newcomer.close());
    return newcomer;
  };
  t.after(() => owner.close());
  await owner.start();
  const reveal = async (newcomer: ReturnType<typeof applicant>, name?: string) => {
    const { begun, nonce } = await begin(newcomer, 'new-mac', name);
    const { ask, challenge } = begun;
    await newcomer.call('device.ask_reveal', { ask, challenge, nonce: nonce.toString('base64url'), request_id: 'reveal' });
    return ask;
  };
  const approve = async (newcomer: ReturnType<typeof applicant>, name?: string) => {
    const ask = await reveal(newcomer, name);
    const outcome = newcomer.call('device.ask_wait', { ask });
    await owner.call('device.ask_decide', { ask, approve: true });
    const approved = (await outcome) as DevicesMethods['device.ask_wait']['result'];
    assert.equal(approved.state, 'approved');
    return approved.grant;
  };

  const original = connect();
  const first = await approve(original);
  original.close();
  await assert.rejects(begin(connect(), 'different-node'), { gate: 'device_ask' });
  const differentKey = connect(randomBytes(32).toString('base64url'));
  const conflictingAsk = await reveal(differentKey);
  await assert.rejects(owner.call('device.ask_decide', { ask: conflictingAsk, approve: true }), { code: 'refused' });

  const retry = connect();
  const recovered = await approve(retry, 'Renamed Mac');
  assert.equal(recovered.device, first.device);
  assert.notEqual(recovered.token, first.token);
  assert.equal(daemon.pairing.knows(first.token), false);
  const hello = await retry.call('hello', { client: 'mac-test', protocol: PROTOCOL, token: recovered.token });
  const { caller } = hello as { caller: { device: string; name: string } };
  assert.equal(caller.device, first.device);
  assert.equal(caller.name, 'New Mac');
  await assert.rejects(begin(connect()), { gate: 'device_ask' });
});

test('fake Mac approval is visible only to the person who can decide it', async (t) => {
  const now = new Date();
  const { daemon, client: owner, net } = setup({ daemon: { now: () => now } });
  const other = second(daemon, net, { role: 'member', person: 'p2' });
  const newcomer = applicant(daemon);
  t.after(() => {
    newcomer.close();
    owner.close();
    other.close();
  });
  const seen: Event[] = [];
  const otherSaw: Event[] = [];
  owner.onEvent((event) => seen.push(event));
  other.onEvent((event) => otherSaw.push(event));
  await Promise.all([owner.start(), other.start()]);
  await Promise.all([owner.subscribe(['device_asks']), other.subscribe(['device_asks'])]);
  const nonce = randomBytes(32);
  const commitment = createHash('sha256').update(nonce).digest('base64url');
  const begun = (await newcomer.call('device.ask', { name: 'New Mac', node: 'new-mac', commitment, request_id: 'ask' })) as {
    ask: string;
    challenge: string;
  };
  assert.deepEqual(await owner.call('device.asks', {}), { asks: [] });
  assert.deepEqual(
    await newcomer.call('device.ask_reveal', {
      ...begun,
      nonce: nonce.toString('base64url'),
      request_id: 'reveal',
    }),
    { accepted: true },
  );
  await until(() => seen.some((event) => event.type === 'device.ask_changed'), 'the person’s approval event');
  const pending = await owner.call('device.asks', {});
  assert.equal(pending.asks[0]?.id, begun.ask);
  assert.match(pending.asks[0]?.code ?? '', /^\d{6}$/);
  assert.equal(pending.asks[0]?.state, 'waiting');
  assert.equal(pending.asks[0]?.email, 'owner@example.com');
  assert.deepEqual(await other.call('device.asks', {}), { asks: [] });
  assert.deepEqual(otherSaw, []);
  const outcome = newcomer.call('device.ask_wait', { ask: begun.ask });
  await owner.call('device.ask_decide', { ask: begun.ask, approve: false });
  assert.deepEqual(await outcome, { state: 'refused' });
  await until(() => seen.filter((event) => event.type === 'device.ask_changed').length === 2, 'the refusal event');
  assert.deepEqual(await owner.call('device.asks', {}), {
    asks: [{ id: begun.ask, name: 'New Mac', email: 'owner@example.com', state: 'refused', at: daemon.iso() }],
  });
  // Decided again, it is the settled refusal the live daemon gives; an id never seen stays start again.
  const again = (ask: string, asked: 'approve' | 'refuse') =>
    owner.call('device.ask_decide', { ask, approve: asked === 'approve' }).then(
      () => assert.fail('decided twice'),
      (e: { data: Record<string, unknown> }) => e.data,
    );
  const late = await again(begun.ask, 'approve');
  assert.equal(late.gate, 'settled');
  assert.equal(late.reason, 'Already refused');
  assert.deepEqual(late.settled, {
    outcome: 'refused',
    same: false,
    by: null,
    device: null,
    at: Math.floor(Date.parse(daemon.iso()) / 1000),
  });
  assert.deepEqual(((await again(begun.ask, 'refuse')).settled as { same: boolean }).same, true);
  assert.equal((await again('never-seen', 'approve')).gate, 'device_ask');
  assert.deepEqual(await other.call('device.asks', {}), { asks: [] });
  assert.deepEqual(otherSaw, []);
});

test('device-asks seed can be decided and reads only the five latest outcomes from the last day', async (t) => {
  let now = Date.now();
  const { daemon, client } = setup({ daemon: { now: () => new Date(now) } });
  t.after(() => client.close());
  applySeeds(daemon, 'device-asks');
  const seen: Event[] = [];
  client.onEvent((event) => seen.push(event));
  await client.start();
  await client.subscribe(['device_asks']);
  const { asks } = await client.call('device.asks', {});
  assert.deepEqual(
    asks.map((row) => row.state),
    ['waiting', 'approved', 'refused', 'ended'],
  );
  const pending = asks[0];
  assert.equal(pending.code, '038291');
  await client.call('device.ask_decide', { ask: pending.id, approve: true });
  assert.deepEqual((await client.call('device.asks', {})).asks[0], {
    id: pending.id,
    name: pending.name,
    email: pending.email,
    state: 'approved',
    at: daemon.iso(),
  });

  for (const node of ['first-mac', 'second-mac']) {
    now += 60_000;
    const newcomer = applicant(daemon);
    t.after(() => newcomer.close());
    t.mock.timers.enable({ apis: ['setTimeout'] });
    const {
      begun: { ask, challenge, expires_at },
      nonce,
    } = await begin(newcomer, node);
    await newcomer.call('device.ask_reveal', { ask, challenge, nonce: nonce.toString('base64url'), request_id: 'reveal' });
    const count = seen.filter((event) => event.type === 'device.ask_changed').length;
    t.mock.timers.tick(Date.parse(expires_at) - now);
    now = Date.parse(expires_at) + 1;
    t.mock.timers.reset();
    await until(() => seen.filter((event) => event.type === 'device.ask_changed').length === count + 1, 'the expiry event');
    const { asks: afterExpiry } = await client.call('device.asks', {});
    assert.deepEqual(afterExpiry[0], { id: ask, name: 'New Mac', email: pending.email, state: 'ended', at: expires_at });
  }
  await until(() => seen.filter((event) => event.type === 'device.ask_changed').length === 5, 'the approval, reveal and expiry events');
  const { asks: retained } = await client.call('device.asks', {});
  assert.deepEqual(
    retained.map((row) => row.state),
    ['ended', 'ended', 'approved', 'approved', 'refused'],
  );
  now = Date.parse(retained[0].at) + 24 * 60 * 60_000;
  assert.deepEqual(await client.call('device.asks', {}), { asks: [] });
});
