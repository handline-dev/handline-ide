import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { second, setup } from '#src/helpers.ts';

const ARCH = 'handline.architect'; // local-ref-ok: a fixture agent name
const MIN = 60_000;

/** A task its agent asks the founder on, on a clock the test moves; `row` is where the ask stands in requests.view. */
async function asked() {
  let now = new Date(2026, 10, 2, 8, 0).getTime();
  const s = setup({ client: 'boss', daemon: { now: () => new Date(now) } });
  await s.client.start();
  const agent = second(s.daemon, s.net, { role: 'agent', client: ARCH });
  await agent.start();
  let n = 0;
  const request_id = () => `ask-${n++}`;
  const open = async () => (await s.client.call('task.new', { owner: ARCH, title: 't', body: 'b', request_id: request_id() })).task;
  const task = await open();
  const view = () => s.client.call('requests.view', {});
  return {
    open,
    task,
    view,
    pass: (minutes: number) => new Date((now += minutes * MIN)).toISOString(),
    ask: (from?: string, on = task) =>
      agent.call('task.comment.add', { task: on, text: 'A or B?', turn: 'human', ...(from && { from }), request_id: request_id() }),
    note: (from: string) => agent.call('task.comment.add', { task, text: 'news', from, request_id: request_id() }),
    later: (entry: { until: string } | { after_task: number } | null) =>
      s.client.call('prefs.set', { changes: { nav: { later: { [`task:${task}`]: entry } } }, request_id: request_id() }),
    kept: async () => (await s.client.call('prefs.get', {})).nav.later?.[`task:${task}`],
    end: (on: number) => s.client.call('task.done', { task: on, evidence: 'x', request_id: request_id() }),
    row: async () => {
      const v = await view();
      const put = v.later.find((r) => r.task === task);
      const turn = v.turn.findIndex((r) => r.task === task);
      return put ? { later: put.later } : { place: turn, at: v.turn[turn]?.last_at };
    },
    close: () => [agent, s.client].forEach((c) => c.close()),
  };
}

test('an ask dated from a day waits in later, in no count, until 09:00 that day; asked again without a day it is asked now', async () => {
  const t = await asked();
  const before = (await t.view()).counts;
  await t.ask('2026-11-02');
  const nine = new Date(2026, 10, 2, 9, 0).toISOString();
  assert.deepEqual(await t.row(), { later: { until: nine } });
  const { counts, later } = await t.view();
  assert.deepEqual([counts.turn, counts.new], [before.turn, before.new]);
  assert.ok(!('from' in later[0]) && !('asked' in later[0]));
  t.pass(61);
  assert.deepEqual(await t.row(), { place: 0, at: nine });
  await t.ask();
  assert.deepEqual(await t.row(), { place: 0, at: nine }, 'asked again after its day, it has waited since that day');
  await t.ask('2026-11-02T14:00');
  assert.deepEqual(await t.row(), { later: { until: new Date(2026, 10, 2, 14, 0).toISOString() } });
  const again = t.pass(1);
  await t.ask();
  assert.deepEqual(await t.row(), { place: 0, at: again });
  t.close();
});

test('from is refused for a time that has passed, for no time at all and with no turn to a person', async () => {
  const t = await asked();
  const bad = (e: RpcError) => e.code === 'bad_request' && e.data?.field === 'from';
  for (const from of ['2026-11-01', '2026-11-02T07:59', 'tomorrow', '2027-02-30', '2027-02-30T10:00:00Z', '2027-01-01T24:00'])
    await assert.rejects(t.ask(from), bad);
  await assert.rejects(t.note('2099-01-01'), bad);
  assert.deepEqual(await t.row(), { place: -1, at: undefined });
  t.close();
});

test('a put-off ends with a new ask, with Now and with its task, and the row is back on top at that time', async () => {
  const t = await asked();
  await t.ask();
  t.pass(1);
  await t.later({ until: '2099-01-01T09:00:00+09:00' });
  assert.deepEqual(await t.row(), { later: { until: '2099-01-01T00:00:00.000Z' } });
  const anew = t.pass(1);
  await t.ask();
  assert.deepEqual(await t.row(), { place: 0, at: anew });

  const now = t.pass(1);
  await t.later({ until: '1970-01-01T00:00:00Z' });
  assert.deepEqual(await t.kept(), { until: now });
  t.pass(1);
  await t.ask(undefined, await t.open());
  assert.deepEqual(await t.row(), { place: 1, at: now });

  const other = await t.open();
  await t.later({ after_task: other });
  assert.deepEqual(await t.row(), { later: { after_task: other } });
  const ended = t.pass(1);
  await t.end(other);
  assert.deepEqual(await t.row(), { place: 0, at: ended });
  t.close();
});

test("the founder's own put-off stands over the agent's day both ways, and null gives that day back", async () => {
  const t = await asked();
  await t.ask('2099-01-01T00:00:00Z');
  const now = t.pass(1);
  await t.later({ until: '1970-01-01T00:00:00Z' });
  assert.deepEqual(await t.row(), { place: 0, at: now });
  await t.later({ until: '2100-01-01T00:00:00Z' });
  assert.deepEqual(await t.row(), { later: { until: '2100-01-01T00:00:00.000Z' } });
  await t.later(null);
  assert.deepEqual(await t.row(), { later: { until: '2099-01-01T00:00:00.000Z' } });
  t.close();
});
