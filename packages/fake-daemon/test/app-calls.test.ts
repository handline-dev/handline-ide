import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type DocNotice, type RpcError } from '@handline/client';
import { applyChanges } from '#src/docs.ts';
import { second, setup, until } from '#src/helpers.ts';

const ARCH = 'handline.architect'; // local-ref-ok: a fixture agent name
const AUD = 'handline.auditor'; // local-ref-ok: a fixture agent name
const PATH = 'docs/notes.md';
const fail = (e: unknown) => ({ code: (e as RpcError).data?.code, gate: (e as RpcError).data?.gate });

test('a shared doc takes a push at its version, tells every connection that has it open, and writes the file', async () => {
  const s = setup();
  await s.client.start();
  const other = second(s.daemon, s.net);
  await other.start();
  const seen: DocNotice[] = [];
  other.onDoc((n) => seen.push(n));
  const opened = await s.client.call('doc.open', { agent: ARCH, path: PATH });
  assert.equal(opened.text, '# Notes\n\n- the File tab\n');
  await other.call('doc.open', { agent: ARCH, path: PATH });
  const updates = [{ client: 'c1', changes: [9, [0, '- a line', ''], 15] }];
  const pushed = await s.client.call('doc.push', { agent: ARCH, path: PATH, doc: opened.doc, version: 0, updates, request_id: 'd1' });
  assert.equal(pushed.version, 1);
  await until(() => seen.length === 1, 'doc_changed');
  assert.equal((await s.client.call('file.read', { agent: ARCH, path: PATH })).text, '# Notes\n\n- a line\n- the File tab\n');
  const behind = await s.client
    .call('doc.push', { agent: ARCH, path: PATH, doc: opened.doc, version: 0, updates, request_id: 'd2' })
    .catch(fail);
  assert.deepEqual(behind, { code: 'refused', gate: 'behind' });
  assert.equal((await other.call('doc.pull', { agent: ARCH, path: PATH, doc: opened.doc, version: 0 })).updates.length, 1);
  assert.equal(fail(await other.call('doc.pull', { agent: ARCH, path: PATH, doc: 'doc-x', version: 0 }).catch((e) => e)).gate, 'reopen');
  await other.call('doc.close', { agent: ARCH, path: PATH });
  assert.equal(
    fail(await other.call('doc.pull', { agent: ARCH, path: PATH, doc: opened.doc, version: 1 }).catch((e) => e)).code,
    'not_found',
  );
  other.close();
  s.client.close();
});

test('a change set whose lengths do not add up to the document is refused', () => {
  assert.equal(applyChanges('abc', [1, [1, 'X'], 1]), 'aXc');
  assert.throws(() => applyChanges('abc', [1, [1, 'X']]), /do not add up/);
  assert.throws(() => applyChanges('abc', [4]), /more than the document/);
  assert.throws(() => applyChanges('a😀', [2, [1]]), /in two/);
});

test('agent.rename changes the name the agent goes by and keeps its key; a taken name is refused', async () => {
  const s = setup();
  await s.client.start();
  await s.client.call('agent.rename', { agent: ARCH, to: 'planner', request_id: 'r1' });
  const a = await s.client.call('agent.get', { agent: ARCH });
  assert.deepEqual([a.key, a.name], [ARCH, 'planner']);
  const taken = await s.client.call('agent.rename', { agent: AUD, to: 'planner', request_id: 'r2' }).catch(fail);
  assert.deepEqual(taken, { code: 'refused', gate: 'state' });
  s.client.close();
});

test('proposal.stop ends a running command stopped, and is refused once it is not running', async () => {
  const s = setup();
  await s.client.start();
  s.daemon.raiseProposal({
    id: 70,
    kind: 'run',
    agent: ARCH,
    title: 'run',
    diff: 'run: sleep 9',
    state: 'approved',
    run: { command: 'sleep 9', cwd: '/work', risks: [], secrets: [], state: 'running', terminal: '%run9' },
  });
  await s.client.call('proposal.stop', { proposal: 70, request_id: 'p1' });
  assert.equal(s.daemon.proposals.find(70).run?.state, 'stopped');
  assert.deepEqual(await s.client.call('proposal.stop', { proposal: 70, request_id: 'p2' }).catch(fail), {
    code: 'refused',
    gate: 'settled',
  });
  s.client.close();
});

test('app.state is the Mac app own call, and node.promote is no method of a master', async () => {
  const s = setup({ client: 'electron' });
  await s.client.start();
  assert.deepEqual(await s.client.call('app.state', { version: '1.2.3' }), {});
  const web = second(s.daemon, s.net);
  await web.start();
  assert.deepEqual(await web.call('app.state', { version: '1.2.3' }).catch(fail), { code: 'refused', gate: 'app' });
  assert.equal(fail(await web.call('node.promote', {}).catch((e) => e)).code, 'bad_request');
  web.close();
  s.client.close();
});

test('a doc whose last connection closed is loaded again: a new id, from version 0', async () => {
  const s = setup();
  await s.client.start();
  const first = await s.client.call('doc.open', { agent: ARCH, path: PATH });
  const updates = [{ client: 'c1', changes: [[0, 'x'], first.text.length] }];
  await s.client.call('doc.push', { agent: ARCH, path: PATH, doc: first.doc, version: 0, updates, request_id: 'd1' });
  s.client.close();
  const next = second(s.daemon, s.net);
  await next.start();
  const again = await next.call('doc.open', { agent: ARCH, path: PATH });
  assert.notEqual(again.doc, first.doc);
  assert.deepEqual([again.version, again.text.slice(0, 2)], [0, 'x#']);
  next.close();
});
