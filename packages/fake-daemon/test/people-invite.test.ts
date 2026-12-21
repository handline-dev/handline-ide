import { test } from 'node:test';
import assert from 'node:assert/strict';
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
  daemon.people.acceptInvite(first.person, account);
  const accepted = await row(owner);
  assert.deepEqual(told, ['people.changed']);
  assert.equal(accepted?.join_state, 'accepted');
  assert.equal(accepted.handle, null);
  assert.equal(accepted.invited_at, pending.invited_at);
  assert.equal(accepted.invited_until, pending.invited_until);
  assert.equal(accepted.invite_link, undefined);
  assert.deepEqual(accepted.account, account);
  const seenByMember = await row(member);
  assert.equal(seenByMember?.join_state, 'accepted');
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
