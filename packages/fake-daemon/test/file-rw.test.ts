import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup } from '#src/helpers.ts';

const ARCH = 'handline.architect';
const PATH = 'docs/notes.md';

test('file.read gives the text with an etag, and file.write takes it back and gives the next', async () => {
  const { client } = setup();
  await client.start();
  const r = await client.call('file.read', { agent: ARCH, path: PATH });
  assert.match(r.text, /^# Notes/);
  assert.equal(r.truncated, false);
  const w = await client.call('file.write', { agent: ARCH, path: PATH, text: 'new', etag: r.etag, request_id: 'op-w1' });
  assert.notEqual(w.etag, r.etag);
  assert.equal((await client.call('file.read', { agent: ARCH, path: PATH })).text, 'new');
  await assert.rejects(
    client.call('file.write', { agent: ARCH, path: PATH, text: 'x', etag: r.etag, request_id: 'op-w2' }),
    /changed since that etag/,
  );
  client.close();
});

test('file.write makes a new file only with an empty etag, and refuses what the daemon never writes', async () => {
  const { client } = setup();
  await client.start();
  await client.call('file.write', { agent: ARCH, path: 'docs/new.json', text: '{}', etag: '', request_id: 'op-n1' });
  await assert.rejects(
    client.call('file.write', { agent: ARCH, path: 'docs/new.json', text: '{}', etag: '', request_id: 'op-n2' }),
    /changed since/,
  );
  for (const path of ['.claude/settings.json', '.github/x.md', 'package.json', 'src/main.go', 'hooks/a.md'])
    await assert.rejects(
      client.call('file.write', { agent: ARCH, path, text: 'x', etag: '', request_id: `op-${path}` }),
      /not a file the daemon writes/,
    );
  for (const path of ['../x.md', '/a/../x.md', 'a//b.md'])
    await assert.rejects(client.call('file.read', { agent: ARCH, path }), /a file's path/);
  for (const path of ['~/.handline/.credentials.json', '/work/handline/.env', 'certs/site.pem'])
    await assert.rejects(client.call('file.read', { agent: ARCH, path }), /holds a login or key/);
  client.close();
});

test('file.read and file.write open an absolute path with no agent, only inside the workspace folders', async () => {
  const { client } = setup();
  await client.start();
  const full = `/work/handline/${PATH}`;
  const r = await client.call('file.read', { path: full });
  assert.match(r.text, /^# Notes/);
  await client.call('file.write', { path: full, text: 'new', etag: r.etag, request_id: 'op-a1' });
  assert.equal((await client.call('file.read', { agent: ARCH, path: PATH })).text, 'new');
  const got = await client.call('file.get', { path: full });
  assert.equal(Buffer.from(got.data, 'base64').toString(), 'new');
  await assert.rejects(client.call('file.read', { path: PATH }), /relative path/);
  await assert.rejects(client.call('file.read', { path: '/etc/hosts' }), /outside the workspace folders/);
  await assert.rejects(
    client.call('file.write', { path: '/etc/x.md', text: 'x', etag: '', request_id: 'op-a2' }),
    /outside the workspace folders/,
  );
  await assert.rejects(client.call('file.read', { path: '/work/handline/docs/shot.jpg' }), /not text/);
  client.close();
});

test('a file over 1 MiB is read in part and never written back', async () => {
  const { client } = setup();
  await client.start();
  const r = await client.call('file.read', { agent: ARCH, path: 'docs/big.md' });
  assert.equal(r.truncated, true);
  assert.equal(r.text.length, 1 << 20);
  await assert.rejects(
    client.call('file.write', { agent: ARCH, path: 'docs/big.md', text: r.text, etag: r.etag, request_id: 'op-big' }),
    /over 1 MiB/,
  );
  client.close();
});

test('file.get serves a picture and a video by path in chunks, and refuses a path outside the folders and a key file', async () => {
  const { client } = setup();
  await client.start();
  for (const [p, mime] of [
    [{ agent: ARCH, path: 'docs/shot.jpg' }, 'image/jpeg'],
    [{ path: '/work/handline/docs/demo.mp4' }, 'video/mp4'],
  ] as const) {
    let off = 0;
    for (;;) {
      const r = await client.call('file.get', { ...p, offset: off });
      assert.equal(r.mime, mime);
      off += Buffer.from(r.data, 'base64').length;
      if (r.done) {
        assert.equal(off, r.bytes);
        break;
      }
    }
  }
  await assert.rejects(client.call('file.get', { path: '/etc/hosts' }), /outside the workspace folders/);
  await assert.rejects(client.call('file.get', { path: '/work/handline/.env' }), /holds a login or key/);
  await assert.rejects(client.call('file.get', { path: 'docs/shot.jpg' }), /relative path/);
  client.close();
});
