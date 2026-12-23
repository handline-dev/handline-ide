import assert from 'node:assert/strict';
import { readdirSync } from 'node:fs';
import { test } from 'node:test';
import { checkParams, SPEC_FILES } from '#src/params.ts';

test('every file of contract/spec is read for the params it names', () => {
  const folder = readdirSync(new URL('../../../contract/spec/', import.meta.url))
    .filter((f) => f.endsWith('.json'))
    .map((f) => f.slice(0, -5))
    .sort();
  assert.deepEqual(Object.keys(SPEC_FILES).sort(), folder);
});

test('a param the spec refuses is bad_request naming it; a null and a key the spec does not list pass', () => {
  const field = (method: string, p: Record<string, unknown>) => {
    try {
      checkParams(method, p);
      return null;
    } catch (e) {
      return (e as { data: { field: string } }).data.field;
    }
  };
  assert.equal(field('task.get', { task: 'one' }), 'task');
  assert.equal(field('task.get', {}), 'task');
  assert.equal(field('load.get', { minutes: 10081 }), 'minutes');
  assert.equal(field('task.new', { owner: 'x', title: 't', tags: ['Upper'], request_id: 'r' }), null);
  assert.equal(field('task.get', { task: 1, extra: true }), null);
  assert.equal(field('presence.office', { workspace: null, request_id: 'r' }), null);
  assert.equal(field('no.such.method', { anything: 1 }), null);
});
