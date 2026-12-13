import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type Event, type RpcError } from '@handline/client';
import { second, setup, until } from '#src/helpers.ts';
import { tid } from '#src/session.ts';

const code = (want: string, gate?: string) => (e: RpcError) => e.code === want && (gate === undefined || e.gate === gate);

test("a member is refused another person's agent's transcript, steps and terminal, after the call's own checks", async () => {
  const { daemon, client: member } = setup({ role: 'member' });
  await member.start();
  const s = [...daemon.sessions.values()].find((x) => x.hasTerminal)!;
  const agent = s.fx.name;
  const item = daemon.chat.seedItem(agent, { kind: 'tool', tool: 'Bash', text: 'make' });
  await assert.rejects(member.call('chat.step', { agent: 'no.such', item }), code('not_found'));
  await assert.rejects(member.call('chat.step', { agent, item }), code('refused', 'owner'));
  await assert.rejects(member.call('chat.transcript', { agent, before: 1, since: 1 }), code('bad_request'));
  await assert.rejects(member.call('chat.transcript', { agent }), code('refused', 'owner'));
  await assert.rejects(member.call('terminal.attach', { agent, format: 'nope' as 'text' }), code('bad_request'));
  await assert.rejects(member.call('terminal.attach', { agent }), code('refused', 'owner'));
  await assert.rejects(member.call('terminal.history', { terminal: 'no-such', before: 10, limit: 5 }), code('not_found'));
  await assert.rejects(member.call('terminal.history', { terminal: tid(s), before: 10, limit: 5 }), code('refused', 'owner'));
  const typing = { terminal: tid(s), request_id: 'r1' };
  await assert.rejects(member.call('terminal.input', { ...typing, data: '' }), code('bad_request'));
  await assert.rejects(member.call('terminal.input', { ...typing, data: 'aGk=' }), code('refused', 'owner'));
  await assert.rejects(member.call('terminal.resize', { ...typing, cols: 100, rows: 30 }), code('refused', 'owner'));

  const founder = second(daemon, { down: false });
  await founder.start();
  assert.equal((await founder.call('chat.step', { agent, item })).id, item);
  assert.ok((await founder.call('chat.transcript', { agent })).items.length > 0);
  founder.close();
  member.close();
});

test("a member's chat.locate has the messages and no transcript, and the transcript events are kept from them", async () => {
  const { daemon, client: member } = setup({ role: 'member' });
  await member.start();
  const founder = second(daemon, { down: false });
  await founder.start();
  const agent = [...daemon.sessions.keys()][0];
  daemon.chat.seedItem(agent, { kind: 'reply', text: 'before', at: '2026-10-01T00:00:00.000Z' });
  const id = daemon.chat.seed(agent, { body: 'here', from: 'human', to: agent, at: '2026-10-01T00:00:10.000Z' });
  daemon.chat.seedItem(agent, { kind: 'reply', text: 'after', at: '2026-10-01T00:00:20.000Z' });
  const request = daemon.chat.find(id).ref!;
  const got = await member.call('chat.locate', { request });
  assert.deepEqual([got.message.id, got.transcript, got.transcript_more_older, got.transcript_more_newer], [id, [], false, false]);
  assert.equal((await founder.call('chat.locate', { request })).transcript.length, 1);

  const seen = { member: [] as Event[], founder: [] as Event[] };
  member.onEvent((e) => seen.member.push(e));
  founder.onEvent((e) => seen.founder.push(e));
  await member.subscribe(['chat']);
  await founder.subscribe(['chat']);
  daemon.chat.addItem(agent, { kind: 'reply', text: 'live' });
  await until(() => seen.founder.some((e) => e.type === 'chat.transcript'), 'the founder gets the item');
  assert.equal(
    seen.member.some((e) => e.type === 'chat.transcript'),
    false,
  );
  founder.close();
  member.close();
});
