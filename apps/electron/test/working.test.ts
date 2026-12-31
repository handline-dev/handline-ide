import { test } from 'node:test';
import assert from 'node:assert/strict';
import { until } from '@handline/fake-daemon/helpers';
import { countWorking, type WorkingFeed } from '#src/working.ts';

/** A connection whose list answers are given by hand and whose events and states the test raises. */
function feed() {
  const on: Record<string, (x: never) => void> = {};
  const reads: { answer: (agents: unknown[], cursor?: number) => void; fail: () => void }[] = [];
  const hear = (name: string) => (f: (x: never) => void) => {
    on[name] = f;
    return () => undefined;
  };
  const client = {
    onEvent: hear('event'),
    onGap: hear('gap'),
    onResume: hear('resume'),
    onState: hear('state'),
    start: async () => undefined,
    subscribe: async () => undefined,
    call: () =>
      new Promise((resolve, reject) =>
        reads.push({ answer: (agents, cursor = 0) => resolve({ agents, cursor }), fail: () => reject(new Error('no answer')) }),
      ),
  } as unknown as WorkingFeed;
  const told: (number | null)[] = [];
  countWorking(client, (n) => told.push(n));
  const emit = (name: string, x?: unknown) => on[name](x as never);
  let cursor = 100;
  const changed = (key: string, state: string, more = {}) =>
    emit('event', { type: 'agent.changed', cursor: ++cursor, data: { key, state, ...more } });
  return { reads, told, emit, changed };
}

const settle = () => new Promise((r) => setImmediate(r));

test('the count follows an agent that starts and ends a turn, with one read of the list', async () => {
  const f = feed();
  await until(() => f.reads.length === 1);
  f.reads[0].answer([
    { key: 'a', state: 'running' },
    { key: 'b', state: 'idle' },
  ]);
  await settle();
  f.changed('b', 'running');
  f.changed('a', 'idle');
  f.changed('b', 'idle');
  f.changed('c', 'running');
  f.emit('event', { type: 'agent.removed', cursor: 999, data: { key: 'c' } });
  assert.deepEqual(f.told, [1, 2, 1, 0, 1, 0]);
  assert.equal(f.reads.length, 1);
});

test('what an event says while the list is read wins over its answer', async () => {
  const f = feed();
  await until(() => f.reads.length === 1);
  f.changed('a', 'idle');
  f.changed('b', 'running');
  f.reads[0].answer([{ key: 'a', state: 'running' }]);
  await settle();
  assert.deepEqual(f.told, [1]);
});

test("another person's seat of an agent counts for nothing", async () => {
  const f = feed();
  await until(() => f.reads.length === 1);
  f.reads[0].answer([{ key: 'a', state: 'idle', owner: 'p1' }]);
  await settle();
  f.changed('a~p2', 'running', { owner: 'p2', hired_from: 'a' });
  f.changed('t', 'running', { owner: 'p1', hired_from: 'a' });
  assert.deepEqual(f.told, [0, 1]);
});

test('a daemon that does not answer gives no number, and the list is read again once it is back', async () => {
  const f = feed();
  await until(() => f.reads.length === 1);
  f.emit('state', 'reconnecting');
  f.reads[0].answer([{ key: 'a', state: 'running' }]); // of the connection that went
  await settle();
  f.changed('a', 'running');
  f.reads[1]?.fail();
  await settle();
  assert.equal(f.told.at(-1), null);
  f.emit('resume', {});
  const last = f.reads.at(-1)!;
  last.answer([{ key: 'a', state: 'running' }]);
  await settle();
  assert.equal(f.told.at(-1), 1);
});

test("a resume's replay of events older than the answer changes nothing", async () => {
  const f = feed();
  await until(() => f.reads.length === 1);
  f.changed('a', 'running'); // cursor 101, replayed while the list is read
  f.reads[0].answer([{ key: 'a', state: 'idle' }], 102);
  await settle();
  f.changed('a', 'running'); // cursor 102, replayed after the answer
  assert.deepEqual(f.told, [0]);
  f.changed('a', 'running');
  assert.deepEqual(f.told, [0, 1]);
});

test('a gap reads the list again; a read the daemon refused is asked again after a while', async (t) => {
  const f = feed();
  await until(() => f.reads.length === 1);
  t.mock.timers.enable({ apis: ['setTimeout'] });
  f.reads[0].fail();
  await settle();
  assert.deepEqual(f.told, [null]);
  t.mock.timers.tick(10_000);
  assert.equal(f.reads.length, 2);
  f.reads[1].answer([{ key: 'a', state: 'running' }]);
  await settle();
  t.mock.timers.tick(60_000);
  assert.equal(f.reads.length, 2);
  f.emit('gap', {});
  assert.equal(f.reads.length, 3);
});
