import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type CallParams, type RpcError } from '@handline/client';
import { second, setup } from '#src/helpers.ts';

const ARCH = 'handline.architect'; // local-ref-ok, a fake agent's key

test("an agent's setting.set is refused with gate founder at every scope, and nothing is written", async () => {
  const s = setup();
  await s.client.start();
  const agent = second(s.daemon, s.net, { role: 'agent', client: ARCH });
  await agent.start();
  const calls: [CallParams<'setting.set'>, RegExp][] = [
    [{ key: 'cluster_name', value: 'zz' }, /hl propose settings cluster_name=<value> --why/],
    [{ agent: ARCH, key: 'cluster_name', value: 'zz' }, /--agent handline\/architect --why/],
    [{ agent: ARCH, key: 'model', value: 'opus' }, /hl propose settings model=<value> --agent/],
    [{ account: 'alpha', key: 'paused', value: false }, /--account alpha --why/],
    [{ device: 'm-fake', key: 'cpu_limit_pct', value: 50 }, /--device m-fake --why/],
    [
      { agent: ARCH, key: 'look', reset: true },
      /hl propose settings --reset look --agent handline\/architect --why "\.\.\." \(--comment <id> names/,
    ],
  ];
  for (const [p, reason] of calls)
    await assert.rejects(agent.call('setting.set', p), (e: RpcError) => e.data?.gate === 'founder' && reason.test(e.message));
  const name = () => s.daemon.admin.cluster(s.daemon.iso()).name;
  assert.notEqual(name(), 'zz');
  assert.match((await s.client.call('setting.set', { key: 'cluster_name', value: 'zz' })).said, /Saved/);
  assert.equal(name(), 'zz');
});
