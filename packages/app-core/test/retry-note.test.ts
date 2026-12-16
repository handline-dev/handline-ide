import assert from 'node:assert/strict';
import { mock, test } from 'node:test';
import { noteRetries } from '#src/retry-note.ts';

test('each new reason is logged once, and a reconnect down past the quiet time is told once until it is back', () => {
  mock.timers.enable({ apis: ['Date'], now: 1_000 });
  let state = (_: string) => {};
  let retry = (_: string) => {};
  const logged: string[] = [];
  let told = 0;
  const client = { onState: (f: typeof state) => void (state = f), onRetry: (f: typeof retry) => void (retry = f) };
  noteRetries(client as never, { log: (r) => logged.push(r), tell: () => told++ });
  state('open');
  retry('closed');
  retry('closed');
  assert.deepEqual([logged, told], [['closed'], 0]);
  mock.timers.tick(10_001);
  retry('refused');
  retry('refused');
  assert.deepEqual([logged, told], [['closed', 'refused'], 1]);
  state('open');
  retry('refused');
  assert.equal(told, 1);
  mock.timers.reset();
});

test('a first connect failing past the quiet time is logged and not told: its own screen says it', () => {
  mock.timers.enable({ apis: ['Date'], now: 1_000 });
  let retry = (_: string) => {};
  const logged: string[] = [];
  let told = 0;
  const client = { onState: () => {}, onRetry: (f: typeof retry) => void (retry = f) };
  noteRetries(client as never, { log: (r) => logged.push(r), tell: () => told++ });
  retry('no answer in 10 s');
  mock.timers.tick(10_001);
  retry('no answer in 10 s');
  assert.deepEqual([logged, told], [['no answer in 10 s'], 0]);
  mock.timers.reset();
});
