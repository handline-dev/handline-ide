import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fakeProof } from './login-releases-waiting.mjs';

test('fake proof is bound to the launch and stays in the isolated device', (t) => {
  const scratch = fs.mkdtempSync(path.join(process.cwd(), '.fake-proof-'));
  t.after(() => fs.rmSync(scratch, { recursive: true, force: true }));
  const root = path.join(scratch, 'device');
  const sessions = path.join(root, 'sessions');
  fs.mkdirSync(sessions, { recursive: true });
  const launch = { session: 'fake-1', transcript: path.join(sessions, '123.jsonl') };
  const start = { kind: 'start', session: 'fake-1', at: 123, tasks: ['T1:doing'] };
  const completed = { kind: 'completed', lines: ['hash'] };
  fs.writeFileSync(path.join(sessions, '123.proof.jsonl'), `${JSON.stringify(start)}\n${JSON.stringify(completed)}\n{"kind":`);
  assert.deepEqual(fakeProof(root, launch), { start, completed: [completed] });
  assert.equal(fakeProof(root, { ...launch, session: 'fake-2' }), null);
  assert.equal(fakeProof(root, { ...launch, transcript: path.join(sessions, '../other.jsonl') }), null);
  const outside = path.join(scratch, 'outside.jsonl');
  fs.writeFileSync(outside, `${JSON.stringify(start)}\n`);
  fs.symlinkSync(outside, path.join(sessions, '456.proof.jsonl'));
  assert.equal(fakeProof(root, { ...launch, transcript: path.join(sessions, '456.jsonl') }), null);
});
