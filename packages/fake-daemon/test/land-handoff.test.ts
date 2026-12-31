import { test } from 'node:test';
import assert from 'node:assert/strict';
import { second, setup } from '#src/helpers.ts';

const WORKER = 'handline.architect'; // local-ref-ok: a fixture agent
const LANDER = 'handline.auditor'; // local-ref-ok: a fixture agent
const TASK = 9001;

test('land.handoff names the handoff_check only for a handoff to the lander, by an agent that does not land', async () => {
  const s = setup();
  await s.client.start();
  const as = async (name: string) => {
    const client = second(s.daemon, s.net, { role: 'agent', name });
    await client.start();
    return client;
  };
  const [worker, lander] = [await as(WORKER), await as(LANDER)];
  s.daemon.tasks.seed({ id: TASK, from: 'human', to: WORKER, title: 'work', state: 'doing' });
  const workspace = (await s.client.call('agents.list', {})).agents.find((a) => a.key === WORKER)!.workspace;
  const rule = (key: string, value: string) => s.daemon.rules.put({ workspace, key, value });
  const named = async (client: typeof worker, agent: string, { to, task = TASK }: { to: string; task?: number }) =>
    (await client.call('land.handoff', { agent, task, to })).command;

  rule('land_by', LANDER);
  assert.equal(await named(worker, WORKER, { to: LANDER }), '', 'no check set');
  rule('handoff_check', 'tools/handoff-check.sh');
  assert.equal(await named(worker, WORKER, { to: LANDER }), 'tools/handoff-check.sh');
  for (const word of ['auditor', 'handline/auditor']) {
    assert.equal(await named(worker, WORKER, { to: word }), 'tools/handoff-check.sh', `the lander as ${word}`);
  }
  assert.equal(await named(worker, WORKER, { to: 'architect' }), '', 'another agent by name');
  await assert.rejects(named(worker, WORKER, { to: ' ' }), (e: { code?: string }) => e.code === 'bad_request');
  assert.equal(await named(worker, WORKER, { to: WORKER }), '', 'to another agent');
  assert.equal(await named(lander, LANDER, { to: LANDER }), '', 'by the lander');
  assert.equal(await named(worker, WORKER, { to: LANDER, task: TASK + 1 }), '', 'no such task');

  await assert.rejects(named(worker, LANDER, { to: LANDER }), (e: { gate?: string }) => e.gate === 'not_self');
  await assert.rejects(named(s.client, WORKER, { to: LANDER }), (e: { gate?: string }) => e.gate === 'role');
  for (const c of [s.client, worker, lander]) c.close();
});
