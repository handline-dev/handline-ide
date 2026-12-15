import { test } from 'node:test';
import assert from 'node:assert/strict';
import { FakeGithub } from '#src/github.ts';
import { SELF_NODE } from '#src/usage.ts';

const ok = (said: string, extra?: object) => ({ accepted: true, said, ...extra });
const by = { caller: 'p2', ok };

test('github.connect waits, then connects the caller and says people.changed at each move; a cancel ends a waiting login', async () => {
  const told: string[] = [];
  const g = new FakeGithub({ emit: (_t, type) => void told.push(type) });
  g.loginMs = 5;
  const started = g.call('github.connect', {}, by) as { login_id: string; device_code: string };
  assert.ok(started.device_code);
  assert.throws(() => g.call('github.connect', {}, by), { code: 'refused' });
  await new Promise((r) => setTimeout(r, 20));
  assert.deepEqual(g.call('github.list', {}, by), {
    connections: [{ person: 'p2', login: 'octo-fake', name: 'Octo Fake', machine: SELF_NODE }],
    login: { login_id: started.login_id, state: 'done', machine: SELF_NODE, account: 'octo-fake' },
  });
  g.loginMs = 10_000;
  const again = g.call('github.connect', {}, by) as { login_id: string };
  g.call('github.connect_cancel', { login_id: again.login_id }, by);
  assert.deepEqual((g.call('github.list', {}, by) as { login: unknown }).login, {
    login_id: again.login_id,
    state: 'cancelled',
    machine: SELF_NODE,
  });
  assert.deepEqual(told, ['people.changed', 'people.changed', 'people.changed', 'people.changed']);
});
