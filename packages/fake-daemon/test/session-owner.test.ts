import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type Event, type RpcError } from '@handline/client';
import { setup, until } from '#src/helpers.ts';
import { tid } from '#src/session.ts';

const code = (want: string) => (e: RpcError) => e.code === want;

// The daemon gives a member their own seat of another person's agent under the agent's name; the fake shows them the agent itself.
test("a member reads another person's agent's transcript, steps and terminal through their own seat, after the call's own checks", async () => {
  const { daemon, client: member } = setup({ role: 'member' });
  await member.start();
  const s = [...daemon.sessions.values()].find((x) => x.hasTerminal)!;
  const agent = s.fx.name;
  const item = daemon.chat.seedItem(agent, { kind: 'tool', tool: 'Bash', text: 'make' });
  await assert.rejects(member.call('chat.step', { agent: 'no.such', item }), code('not_found'));
  assert.equal((await member.call('chat.step', { agent, item })).id, item);
  await assert.rejects(member.call('chat.transcript', { agent, task: 1, limit: 201 }), code('bad_request'));
  assert.ok((await member.call('chat.transcript', { agent, task: 1 })).items.length > 0);
  await assert.rejects(member.call('terminal.attach', { agent, format: 'nope' as 'text' }), code('bad_request'));
  await assert.rejects(member.call('terminal.history', { terminal: 'no-such', before: 10, limit: 5 }), code('not_found'));
  await member.call('terminal.history', { terminal: tid(s), before: 10, limit: 5 });
  member.close();
});

test("a member's chat.locate carries the transcript, and the transcript events reach them", async () => {
  const { daemon, client: member } = setup({ role: 'member' });
  await member.start();
  const agent = [...daemon.sessions.keys()][0];
  daemon.chat.seedItem(agent, { kind: 'reply', text: 'before', at: '2026-10-01T00:00:00.000Z' });
  const id = daemon.chat.seed(agent, { body: 'here', from: 'human', to: agent, at: '2026-10-01T00:00:10.000Z' });
  daemon.chat.seedItem(agent, { kind: 'reply', text: 'after', at: '2026-10-01T00:00:20.000Z' });
  const request = daemon.chat.find(id).ref!;
  assert.equal((await member.call('chat.locate', { request })).transcript.length, 2);

  const seen: Event[] = [];
  member.onEvent((e) => seen.push(e));
  await member.subscribe(['chat']);
  daemon.chat.addItem(agent, { kind: 'reply', text: 'live' });
  await until(() => seen.some((e) => e.type === 'chat.line'), 'the member gets the item');
  member.close();
});
