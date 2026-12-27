import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { RpcError, GroupOp } from '@handline/client';
import { second, setup } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';

async function rig() {
  const { daemon, net, client } = setup();
  applySeeds(daemon, 'groups');
  await client.start();
  const workspace = daemon.spaces.list().find((w) => w.name === 'crew')!.key;
  let n = 0;
  const id = () => `t-${++n}`;
  const list = async () => (await client.call('workspaces.list', {})).workspaces;
  const ws = async () => (await list()).find((w) => w.key === workspace)!;
  const group = async (name: string) => (await ws()).groups!.find((t) => t.name === name)!.id;
  /** The groups as "Core[a b]", temps left out. */
  const groups = async () => {
    const { agents } = await client.call('agents.list', {});
    const of = (t: number) => agents.filter((a) => a.group === t && !a.hired_from).map((a) => a.name);
    return ((await ws()).groups ?? []).map((t) => `${t.name}[${of(t.id).join(' ')}]`).join(' ');
  };
  const change = (op: GroupOp, said?: string) => client.call('groups.change', { workspace, op, said, request_id: id() });
  const undo = (c: unknown) => client.call('groups.undo', { workspace, change: Number(c), request_id: id() });
  return { daemon, net, client, workspace, list, group, groups, change, undo };
}
const START = 'Core[daemon-core daemon-tasks audit-daemon] App[designer ui client town pixel] Business[cpo legal]';
const says = (code: string, words: string) => (e: RpcError) => e.code === code && e.message.includes(words);

test('one workspace has groups and the others none; each change is kept with who and why, and its undo puts it back', async () => {
  const r = await rig();
  assert.equal(await r.groups(), START);
  assert.ok((await r.list()).every((w) => w.key === r.workspace || !('groups' in w)));
  const [core, app, business] = [await r.group('Core'), await r.group('App'), await r.group('Business')];
  const ops: [GroupOp, string][] = [
    [{ op: 'move', agent: 'crew.ui', group: core }, 'moved ui from App to Core'],
    [{ op: 'move', agent: 'lead', group: app }, 'moved lead to App'],
    [{ op: 'rename', group: core, name: ' The  core ' }, 'renamed Core to The core'],
    [{ op: 'remove', group: business }, 'removed Business (cpo, legal)'],
    [{ op: 'reorder', groups: [app, business, core] }, 'ordered the groups App, Business, Core'],
    [{ op: 'make', name: 'Law', agents: ['cpo', 'legal'] }, 'made Law with cpo, legal; Business went with its last agent'],
  ];
  for (const [op, said] of ops) {
    const made = await r.change(op, ' to  try ');
    assert.equal(made.said, said);
    if (op.op === 'make') assert.equal((await r.client.call('groups.changes', { workspace: r.workspace })).changes[0].said, 'to try');
    const undone = await r.undo(made.change);
    assert.equal(undone.said, `undid: ${said}`);
    assert.equal(await r.groups(), START);
    await assert.rejects(r.undo(made.change), says('refused', `undone by change ${undone.change}`));
  }
  const web = await r.change({ op: 'make', name: 'Web', agents: ['lead'] });
  assert.equal(web.group, await r.group('Web'));
  await r.undo(web.change);
  const { changes } = await r.client.call('groups.changes', { workspace: r.workspace, limit: 2 });
  assert.deepEqual(
    changes.map((c) => [c.op, c.by, c.said, c.undoes, c.undone_by]),
    [
      ['undo', 'p1', '', changes[1].id, null],
      ['make', 'p1', '', null, changes[0].id],
    ],
  );
  assert.equal((await r.change({ op: 'move', agent: 'ui', group: app })).change, null);
  r.client.close();
});

test('a temp goes with its agent, and a group with its last one, moved or retired', async () => {
  const r = await rig();
  const temp = async () => (await r.client.call('agents.list', {})).agents.find((a) => a.name === 'ui-2')!.group;
  assert.equal(await temp(), await r.group('App'));
  await assert.rejects(r.change({ op: 'move', agent: 'ui-2', group: null }), says('refused', 'ui-2 goes with ui'));
  await r.change({ op: 'move', agent: 'ui', group: null });
  assert.equal(await temp(), undefined);
  const out = await r.change({ op: 'move', agent: 'cpo', group: null });
  await r.client.call('agent.retire', { agent: 'crew.legal', request_id: 'retire' });
  assert.equal(await r.groups(), 'Core[daemon-core daemon-tasks audit-daemon] App[designer client town pixel]');
  await assert.rejects(r.undo(out.change), says('refused', 'the group cpo was in is gone since'));
  r.client.close();
});

test('what the daemon refuses: a name taken or not one, an undo a later change built on, a stranger', async () => {
  const r = await rig();
  const core = await r.group('Core');
  await assert.rejects(r.change({ op: 'make', name: 'core', agents: ['ui'] }), says('refused', 'there is a group Core already'));
  await assert.rejects(r.change({ op: 'make', name: 'None', agents: ['ui'] }), says('refused', 'the word for no group'));
  await assert.rejects(r.change({ op: 'make', name: 'Web', agents: [] }), says('refused', 'made with its first agent'));
  await assert.rejects(r.change({ op: 'reorder', groups: [core, core, core] }), says('refused', 'names each group'));
  await assert.rejects(r.change({ op: 'move', agent: 'ui' }), says('bad_request', 'null for none'));
  const moved = await r.change({ op: 'move', agent: 'ui', group: core });
  await r.change({ op: 'move', agent: 'ui', group: null });
  await assert.rejects(r.undo(moved.change), says('refused', 'ui was moved since'));
  const agent = second(r.daemon, r.net, { role: 'agent', name: 'handline.auditor' }); // local-ref-ok, a fake agent's key
  await agent.start();
  await assert.rejects(
    agent.call('groups.change', { workspace: r.workspace, op: { op: 'remove', group: core }, request_id: 'far' }),
    (e: RpcError) => e.data?.gate === 'not_self',
  );
  agent.close();
  r.client.close();
});
