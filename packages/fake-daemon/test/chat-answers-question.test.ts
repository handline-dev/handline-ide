import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { ChatMessage, Prompt, TranscriptItem } from '@handline/contract';
import { setup } from '#src/helpers.ts';
import type { Session } from '#src/session.ts';
import type { FakeDaemon } from '#src/daemon.ts';

const TERM = 'handline.term-build'; // a fixture agent, local-ref-ok

const question: Prompt = {
  id: 'ask-1',
  agent: TERM,
  kind: 'question',
  source: 'hook',
  lines: ['Which list goes first?', '1. Gaps', '2. Plan'],
  options: [
    { key: '1', label: 'Gaps' },
    { key: '2', label: 'Plan' },
  ],
  since: '2026-10-01T00:00:00.000Z',
};

/** The agent's session open with the prompt `ask` puts on it, and a started client. */
async function asking(ask: (s: Session, daemon: FakeDaemon) => void) {
  const { daemon, client } = setup();
  daemon.inbox.clear();
  const s = daemon.sessions.get(TERM)!;
  s.open = true;
  ask(s, daemon);
  await client.start();
  const page = async () => (await client.call('chat.page', { agent: TERM })) as { messages: ChatMessage[]; items: TranscriptItem[] };
  const send = async (body: string) =>
    ((await client.call('chat.send', { agent: TERM, body, request_id: body })) as { request: number }).request;
  return { client, s, page, send };
}

test("a person's plain message answers the agent's open question: the card settles with the words and the message names it", async () => {
  const { client, s, page, send } = await asking((s) => (s.prompt = question));
  const request = await send('  Gaps first, then the plan ');
  assert.equal(s.prompt, null);
  assert.equal(s.ended?.['ask-1']?.answer_label, 'Answered');
  const { messages, items } = await page();
  const card = items.find((i) => i.prompt?.id === 'ask-1')!;
  assert.deepEqual([card.open, card.answer?.label, card.answer?.note], [false, 'Answered', 'Gaps first, then the plan']);
  const m = messages.find((x) => x.id === request)!;
  assert.deepEqual([m.answers, m.landing, m.delivered_at], [card.id, 'delivered', null]);
  client.close();
});

const unanswered: [string, (s: Session, daemon: FakeDaemon) => void][] = [
  ['a permission', (s, daemon) => daemon.script.openPrompt(s)],
  ['a question read from the screen', (s) => (s.prompt = { ...question, source: undefined })],
];
for (const [what, ask] of unanswered)
  test(`a message to an agent whose open prompt is ${what} answers nothing and goes as any other`, async () => {
    const { client, s, page, send } = await asking(ask);
    const prompt = s.prompt;
    const request = await send('why push now?');
    assert.equal(s.prompt, prompt);
    const m = (await page()).messages.find((x) => x.id === request)!;
    assert.equal(m.answers, undefined);
    assert.equal(m.landing, 'queued');
    client.close();
  });
