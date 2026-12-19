import { test } from 'node:test';
import assert from 'node:assert/strict';
import { REMIND_MS, RETRY_MAX_MS, RETRY_MS, UpdateFlow } from '#src/update-flow.ts';

test('preparing, ready, failed and idle each say so to the listeners, with the step and the reason', () => {
  const f = new UpdateFlow();
  const seen: string[] = [];
  f.onChange(() => seen.push(`${f.view.phase}|${f.view.step}|${f.view.reason}`));
  f.preparing('Building (2 of 3)', 0.66);
  f.ready({ restart: () => undefined });
  f.failed({ reason: 'vite failed', retry: () => undefined, log: 'log text' });
  f.idle();
  f.idle(); // already idle: nothing to say
  assert.deepEqual(seen, ['preparing|Building (2 of 3)|', 'ready||', 'failed||vite failed', 'idle||']);
  assert.equal(f.log, 'log text');
});

test('a failure reads in plain words; the raw text is kept for Details', () => {
  const f = new UpdateFlow();
  f.failed({ reason: 'ENOSPC: no space left on device, rename /x/apps/web/dist', retry: () => undefined });
  assert.equal(f.view.reason, 'Disk full');
  assert.match(f.log, /ENOSPC/);
});

test('a failure with no plain words names the step it stopped at, else its own first line, never the notice words again', () => {
  const f = new UpdateFlow();
  f.preparing('Downloading', 0.4);
  f.failed({ reason: 'socket hang up', retry: () => undefined });
  assert.equal(f.view.reason, 'Download stopped');
  f.preparing('Building (2 of 3)', 0.66);
  f.failed({ reason: 'exit 1', retry: () => undefined });
  assert.equal(f.view.reason, 'Building (2 of 3) stopped');
  f.ready({ restart: () => undefined });
  f.failed({ reason: 'Error: bad_request: no such method: devices.update_all\n  at call', retry: () => undefined });
  assert.equal(f.view.reason, 'bad_request: no such method: devices.update_all');
  assert.match(f.log, /at call/);
});

test('restart and retry run what the source gave, only in the phase that has them; later only puts off a ready update', () => {
  const f = new UpdateFlow();
  const did: string[] = [];
  f.act('restart');
  f.act('retry');
  f.later();
  assert.deepEqual([did.length, f.view.phase], [0, 'idle']);
  f.ready({ restart: () => did.push('restart') });
  f.act('retry'); // nothing failed
  f.act('restart');
  assert.deepEqual(did, ['restart']);
  f.act('later');
  assert.equal(f.view.phase, 'later');
  f.act('restart'); // the bell row keeps Restart now
  assert.deepEqual(did, ['restart', 'restart']);
  f.failed({ reason: 'x', retry: () => did.push('retry') });
  f.act('retry');
  f.act('later'); // a failure is not put off
  assert.deepEqual([did.at(-1), f.view.phase], ['retry', 'failed']);
});

test('a put-off update is raised again only after a day', () => {
  let t = 0;
  const f = new UpdateFlow(() => t);
  f.ready({ restart: () => undefined });
  f.later();
  t = REMIND_MS - 1;
  assert.equal(f.remind(), false);
  t = REMIND_MS;
  assert.equal(f.remind(), true);
  assert.equal(f.view.phase, 'ready');
  assert.equal(f.remind(), false);
});

test('a failed update is tried again by itself after RETRY_MS; anything newer cancels that', () => {
  const timers: { fn: () => void; ms: number; live: boolean }[] = [];
  const f = new UpdateFlow(Date.now, (fn, ms) => {
    const t = { fn, ms, live: true };
    timers.push(t);
    return () => (t.live = false);
  });
  let tries = 0;
  f.failed({ reason: 'x', retry: () => tries++ });
  assert.equal(timers[0].ms, RETRY_MS);
  timers[0].fn();
  assert.equal(tries, 1);
  f.failed({ reason: 'x', retry: () => tries++ }); // the retry failed too
  assert.equal(timers[1].ms, 2 * RETRY_MS); // a second failure in a row waits twice as long
  f.preparing('Building (1 of 3)', 0);
  assert.equal(timers[1].live, false);
  for (let i = 0; i < 5; i++) f.failed({ reason: 'x', retry: () => tries++ });
  assert.equal(timers.at(-1)!.ms, RETRY_MAX_MS);
  f.idle();
  f.failed({ reason: 'x', retry: () => tries++ });
  assert.equal(timers.at(-1)!.ms, RETRY_MS);
});

test('the version a ready update installs is kept while it is ready or put off, and goes with it', () => {
  const f = new UpdateFlow();
  f.ready({ restart: () => undefined, version: '0.1.17' });
  assert.equal(f.readyVersion, '0.1.17');
  f.later();
  assert.equal(f.readyVersion, '0.1.17');
  f.failed({ reason: 'ENOSPC', retry: () => undefined });
  assert.equal(f.readyVersion, '');
});

test('skip keeps the offered version, goes idle, and that version is not offered again; a newer one is', () => {
  const f = new UpdateFlow();
  const kept: string[] = [];
  f.skipping('', (v) => kept.push(v));
  f.act('skip'); // nothing offered: nothing to skip
  f.ready({ restart: () => undefined, version: '0.42.0' });
  f.act('skip');
  assert.deepEqual(kept, ['0.42.0']);
  assert.equal(f.view.phase, 'idle');
  f.ready({ restart: () => undefined, version: '0.42.0' });
  assert.equal(f.view.phase, 'idle');
  f.ready({ restart: () => undefined, version: '0.43.0' });
  assert.equal(f.view.phase, 'ready');
  assert.equal(f.view.version, '0.43.0');
});

test('a version skipped in an earlier run is not offered', () => {
  const f = new UpdateFlow();
  f.skipping('0.42.0', () => undefined);
  f.ready({ restart: () => undefined, version: '0.42.0' });
  assert.equal(f.view.phase, 'idle');
});
