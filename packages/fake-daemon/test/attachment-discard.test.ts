import assert from 'node:assert/strict';
import { test } from 'node:test';
import { second, setup } from '#src/helpers.ts';

const AGENT = 'handline.auditor'; // local-ref-ok: a fixture's agent
const DRAFT = 'draft-key-for-upload';
type Client = ReturnType<typeof setup>['client'];

let nextRequest = 0;
const request = () => ({ request_id: `discard-test-${++nextRequest}` });
const put = (client: Client, params: Record<string, unknown>) =>
  client.call('attachment.put', { name: 'a.txt', mime: 'text/plain', bytes: 1, data: 'YQ==', ...request(), ...params });
const folder = (client: Client, draft: string) => client.call('attachment.folder', { name: 'docs', draft, ...request() });
const discard = (client: Client, drafts: string[]) => client.call('attachment.discard', { drafts, ...request() });

async function expectCounts(result: ReturnType<typeof discard>, discarded: number, kept: number) {
  const reply = await result;
  assert.equal(reply.accepted, true);
  assert.equal(reply.discarded, discarded);
  assert.equal(reply.kept, kept);
}

test('discard before the first chunk refuses late uploads for the same person for one hour', async (t) => {
  let now = Date.UTC(2026, 0, 1);
  const { client, daemon, net } = setup({ daemon: { now: () => new Date(now) } });
  const phone = second(daemon, net, { role: 'member' });
  const other = second(daemon, net, { role: 'member', person: 'p2' });
  t.after(() => [client, phone, other].forEach((connection) => connection.close()));
  await Promise.all([client.start(), phone.start(), other.start()]);
  await expectCounts(discard(phone, [DRAFT]), 0, 0);
  const state = { code: 'refused', gate: 'state' };
  await assert.rejects(put(client, { draft: DRAFT }), state);
  await assert.rejects(folder(client, DRAFT), state);
  assert.ok((await put(other, { draft: DRAFT })).attachment);
  now += 3_599_999;
  await assert.rejects(put(client, { draft: DRAFT }), state);
  now += 1;
  assert.ok((await put(client, { draft: DRAFT })).attachment);
});

test('discard deletes completed files, folders and partial uploads and keeps sent files', async (t) => {
  const { client, daemon, net } = setup();
  daemon.pairing.here = 'fixture-device';
  const phone = second(daemon, net, { role: 'member' });
  const other = second(daemon, net, { role: 'member', person: 'p2' });
  const agent = second(daemon, net, { role: 'agent', name: AGENT });
  t.after(() => [client, phone, other, agent].forEach((connection) => connection.close()));
  await Promise.all([client.start(), phone.start(), other.start(), agent.start()]);
  const completed = (await put(client, { draft: DRAFT })).attachment!;
  const sent = (await put(client, { draft: DRAFT })).attachment!;
  const partial = await put(client, { draft: DRAFT, bytes: 2 });
  const docs = (await folder(client, DRAFT)).attachment;
  const folderFile = { folder: docs.id, rel_path: 'a.txt' };
  const written = await put(client, folderFile);
  assert.deepEqual(written.attachment, { ...docs, bytes: 1, files: 1 });
  const child = await put(client, { ...folderFile, rel_path: 'b.txt', bytes: 2 });
  await client.call('chat.send', { agent: AGENT, body: '', attachments: [sent.id], ...request() });
  const before = daemon.uploads.count;

  const sameRequest = { drafts: [DRAFT, DRAFT], ...request() };
  await expectCounts(other.call('attachment.discard', sameRequest), 0, 0);
  await expectCounts(phone.call('attachment.discard', sameRequest), 3, 1);
  await assert.rejects(agent.call('attachment.discard', sameRequest), { code: 'refused', gate: 'role' });
  assert.equal(daemon.uploads.count, before - 2);
  await expectCounts(discard(client, [DRAFT]), 0, 1);
  const missing = { code: 'not_found' };
  await assert.rejects(client.call('attachment.get', { id: completed.id }), missing);
  await assert.rejects(client.call('attachment.files', { id: docs.id }), missing);
  for (const { upload } of [partial, child]) await assert.rejects(put(client, { upload, bytes: 2, offset: 1 }), missing);
  assert.equal((await client.call('attachment.get', { id: sent.id })).data, 'YQ==');
  const chat = await client.call('chat.page', { agent: AGENT });
  assert.deepEqual(chat.messages.find((message) => message.attachments?.some(({ id }) => id === sent.id))?.attachments, [sent]);
});

test('draft keys and their placement are validated before mutating attachments', async (t) => {
  const { client } = setup();
  t.after(() => client.close());
  await client.start();
  const badDraft = (error: { code?: string; data?: { field?: string } }) => error.code === 'bad_request' && error.data?.field === 'draft';
  for (const draft of [null, 'short', `${DRAFT}\n`]) {
    await assert.rejects(put(client, { draft }), badDraft);
    await assert.rejects(folder(client, draft as string), badDraft);
  }
  for (const placement of [{ offset: 1 }, { upload: '0000000000000000' }, { folder: '0000000000000000' }, { destination: 'drop' }])
    await assert.rejects(put(client, { draft: DRAFT, ...placement }), badDraft);
  for (const drafts of [DRAFT, [], Array.from({ length: 21 }, () => DRAFT), [DRAFT, 'short']])
    await assert.rejects(
      discard(client, drafts as string[]),
      (error: { code?: string; data?: { field?: string } }) => error.code === 'bad_request' && error.data?.field === 'drafts',
    );
  assert.ok((await put(client, { draft: DRAFT })).attachment);
});
