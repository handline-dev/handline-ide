import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type Event, type RpcError } from '@handline/client';
import type { Prompt, Role } from '@handline/contract';
import { setup, until } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';

const agent = 'handline.term-build'; // local-ref-ok: the always-allow seed's agent
const labels = (p: unknown) => (p as Prompt).options.map((o) => o.label);

/** A client of this role on the always-allow seed, the open prompt also an item between two others in the agent's chat. */
async function seeded(role: Role) {
  const { daemon, client } = setup({ role });
  daemon.inbox.clear(); // the fixtures' own prompt is this agent's too
  applySeeds(daemon, 'always-allow');
  const session = daemon.sessions.get(agent)!;
  session.open = true; // answering needs a session, which the seed leaves closed
  const prompt = session.prompt!;
  daemon.chat.seedItem(agent, { kind: 'prompt', open: true, prompt, at: '2026-10-01T00:00:00.000Z' });
  const message = daemon.chat.seed(agent, { body: 'here', from: 'human', to: agent, at: '2026-10-01T00:00:10.000Z' });
  await client.start();
  return { daemon, client, prompt, request: daemon.chat.find(message).ref! };
}

const offered: [Role, string[]][] = [
  ['owner', ['Allow once', 'Always allow term-build Bash(pnpm --dir apps/web test)', 'Deny']],
  ['member', ['Allow', 'Deny']],
];
for (const [role, want] of offered)
  test(`the ${role} reads a prompt asked before with ${want.length} choices, in every read and event`, async () => {
    const { daemon, client, prompt, request } = await seeded(role);
    const inChat = (items: { prompt?: unknown }[]) => items.filter((i) => i.prompt).map((i) => labels(i.prompt));
    assert.deepEqual((await client.call('prompt.list', { agent })).prompts.map(labels), [want]);
    assert.deepEqual(labels((await client.call('agent.get', { agent })).prompt), want);
    assert.deepEqual(inChat((await client.call('chat.transcript', { agent, task: 1 })).items), [want]);
    assert.deepEqual(inChat((await client.call('chat.page', { agent })).items), [want]);
    assert.deepEqual(inChat((await client.call('chat.locate', { request })).transcript), [want]);

    const seen: Event[] = [];
    client.onEvent((e) => seen.push(e));
    await client.subscribe(['agents', 'chat']);
    daemon.chat.addItem(agent, { kind: 'prompt', open: true, prompt });
    daemon.emit('agents', 'agent.changed', { agent });
    const promptIn = (type: string) => {
      const data = seen.find((e) => e.type === type)?.data as { prompt?: unknown; item?: { prompt?: unknown } } | undefined;
      return data?.item?.prompt ?? data?.prompt;
    };
    await until(() => !!promptIn('chat.line') && !!promptIn('agent.detail'), 'both events');
    assert.deepEqual(labels(promptIn('chat.line')), want);
    assert.deepEqual(labels(promptIn('agent.detail')), want);
    client.close();
  });

test('only the owner can answer always; a member is refused and the prompt stays open', async () => {
  const member = await seeded('member');
  await assert.rejects(
    member.client.answerPrompt(agent, member.prompt.id, 'always'),
    (e: RpcError) => e.code === 'refused' && e.data?.gate === 'role',
  );
  assert.equal(member.daemon.sessions.get(agent)!.prompt, member.prompt);
  await member.client.answerPrompt(agent, member.prompt.id, 'yes');
  member.client.close();

  const owner = await seeded('owner');
  await owner.client.answerPrompt(agent, owner.prompt.id, 'always');
  assert.equal(owner.daemon.sessions.get(agent)!.ended![owner.prompt.id].answer_label, 'Allowed always');
  owner.client.close();
});
