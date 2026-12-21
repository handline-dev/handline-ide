import { test } from 'node:test';
import assert from 'node:assert/strict';
import { second, setup } from '#src/helpers.ts';

const AUD = 'handline.auditor'; // local-ref-ok: a fixture's agent
type Data = { code?: string; field?: string; gate?: string; what?: string };
const fail = (p: Promise<unknown>): Promise<Data | undefined> =>
  p.then(
    () => assert.fail('accepted'),
    (e: { data?: Data }) => e.data,
  );
let n = 0;
const request_id = () => `op-${++n}`;

async function started() {
  const s = setup();
  await s.client.start();
  const put = (p: Record<string, unknown> = {}) =>
    s.client.call('attachment.put', {
      name: 'a.txt',
      mime: 'text/plain',
      bytes: 2,
      data: Buffer.from('hi').toString('base64'),
      request_id: request_id(),
      ...p,
    });
  const send = (p: Record<string, unknown>) => s.client.call('chat.send', { agent: AUD, body: '', request_id: request_id(), ...p });
  const folder = async () => (await s.client.call('attachment.folder', { name: 'docs', request_id: request_id() })).attachment;
  const sent = async (id: number) => (await s.client.call('chat.page', { agent: AUD })).messages.find((m) => m.id === id)!;
  const local = Array.from({ length: 21 }, (_, i) => `/work/docs/${i}.md`);
  for (const path of local) s.daemon.uploads.localFiles.set(path, { mime: 'text/markdown', data: Buffer.from(path) });
  return { ...s, put, send, folder, sent, local };
}

test('chat.send carries 20 paths alone, counts them with the attachments, and checks the count before any path', async () => {
  const { client, daemon, net, put, send, sent, local } = await started();
  const all = [...local.slice(0, 19), '/work/docs'];
  assert.deepEqual((await sent((await send({ refs: all })).request)).refs, all);
  const attachments = [(await put()).attachment!.id];
  const missing = Array.from({ length: 20 }, (_, i) => `/nowhere/${i}`);
  assert.equal((await fail(send({ attachments, refs: missing })))?.field, 'refs');
  assert.equal((await fail(send({ body: `![x](attachment:${attachments[0]})`, refs: missing })))?.field, 'refs');
  assert.equal((await sent((await send({ attachments, refs: local.slice(0, 19) })).request)).refs?.length, 19);
  assert.equal((await fail(send({ refs: ['/nowhere/1'] })))?.what, 'path');
  for (const refs of [[], ['docs/a.md'], ['/work/../a.md'], [local[0], local[0]], [5]])
    assert.equal((await fail(send({ refs })))?.field, 'refs', JSON.stringify(refs));
  const member = second(daemon, net, { role: 'member' });
  await member.start();
  const theirs = member.call('chat.send', { agent: AUD, body: '', refs: [local[0]], request_id: request_id() });
  assert.equal((await fail(theirs))?.gate, 'role');
  member.close();
  client.close();
});

test('a comment carries 20 files by path; 21 are refused before any is looked up', async () => {
  const { client, daemon, local } = await started();
  const { task } = await client.call('task.new', { owner: AUD, title: 't', body: 'b', request_id: request_id() });
  const add = (files: string[]) => client.call('task.comment.add', { task, text: 'see', files, request_id: request_id() });
  await add(local.slice(0, 20));
  const [comment] = (await client.call('task.get', { task })).comments;
  assert.equal(comment.files?.length, 20);
  const got = await client.call('attachment.get', { id: comment.files[0].id });
  assert.equal(Buffer.from(got.data, 'base64').toString(), local[0]);
  assert.equal((await fail(add(local)))?.field, 'files');
  const missing = Array.from({ length: 21 }, (_, i) => `/nowhere/${i}`);
  assert.equal((await fail(add(missing)))?.field, 'files');
  assert.equal((await fail(add([comment.files[0].id])))?.field, 'files');
  const keptBefore = daemon.uploads.count;
  const reply = client.call('task.comment.add', { task, text: 'see', files: [local[0]], reply: 999999, request_id: request_id() });
  assert.equal((await fail(reply))?.code, 'refused');
  assert.equal(daemon.uploads.count, keptBefore);
  assert.equal((await client.call('task.get', { task })).comments.length, 1);
  client.close();
});

test('a folder is filled file by file, is one attachment of a message, and takes nothing once sent', async () => {
  const { client, put, send, folder, sent } = await started();
  const open = await folder();
  assert.deepEqual({ ...open, id: '' }, { id: '', name: 'docs', mime: 'inode/directory', bytes: 0, files: 0 });
  assert.equal((await fail(send({ attachments: [open.id] })))?.field, 'attachments');
  const into = (rel_path: string, p: Record<string, unknown> = {}) => put({ folder: open.id, rel_path, ...p });
  assert.deepEqual((await into('sub/a.txt')).attachment, { ...open, bytes: 2, files: 1 });
  const half = await into('b.txt', { bytes: 4 });
  assert.equal((await fail(send({ attachments: [open.id] })))?.field, 'attachments');
  assert.equal((await fail(into('b.txt')))?.field, 'rel_path');
  await put({ upload: half.upload, offset: 2, bytes: 4 });
  // A refused message leaves the folder its body names open.
  const refusedSend = send({ body: `![x](attachment:${open.id})`, attachments: ['0000000000000000'] });
  assert.equal((await fail(refusedSend))?.what, 'attachment');
  const whole = (await into('empty', { bytes: 0, data: '' })).attachment!;
  assert.deepEqual(whole, { ...open, bytes: 6, files: 3 });
  for (const rel of ['sub/a.txt', 'sub', 'b.txt/c', '../c', '/c']) assert.equal((await fail(into(rel)))?.field, 'rel_path', rel);
  assert.equal((await fail(put({ rel_path: 'c' })))?.field, 'folder');
  assert.deepEqual(
    (await client.call('attachment.files', { id: open.id })).files.map((f) => f.path),
    ['b.txt', 'empty', 'sub/a.txt'],
  );
  const files = await Promise.all(Array.from({ length: 19 }, async () => (await put()).attachment!.id));
  assert.equal((await fail(send({ attachments: [open.id, ...files], refs: ['/nowhere/1'] })))?.field, 'refs');
  const m = await sent((await send({ attachments: [open.id, ...files] })).request);
  assert.equal(m.attachments?.length, 20);
  assert.deepEqual(m.attachments[0], whole);
  assert.equal((await fail(into('late.txt')))?.field, 'folder');
  client.close();
});

test('unsent folders and open uploads share the 60; a folder file past 10 MiB counts toward the 400 MiB unsent', async () => {
  const { client, put, send, folder } = await started();
  const mib = 1024 * 1024;
  const first = await folder();
  await put({ folder: first.id, rel_path: 'a' });
  for (let i = 0; i < 29; i++) await folder();
  for (let i = 0; i < 30; i++) await put({ bytes: 4 });
  assert.equal((await fail(folder()))?.gate, 'limit');
  assert.equal((await fail(put()))?.gate, 'limit');
  await send({ attachments: [first.id] });
  const big = await folder();
  assert.equal((await fail(folder()))?.gate, 'limit');
  assert.ok(big.id);
  client.close();

  const s = await started();
  const into = { folder: (await s.folder()).id };
  await s.put({ ...into, rel_path: 'big', bytes: 395 * mib });
  await s.put({ bytes: 5 * mib - 2 });
  assert.equal((await s.put()).received, 2);
  assert.equal((await fail(s.put({ ...into, rel_path: 'more', bytes: 1 * mib })))?.gate, 'limit');
  assert.equal((await fail(s.put()))?.gate, 'limit');
  s.client.close();
});
