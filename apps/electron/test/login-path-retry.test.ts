import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { LoginPathRetry } from '#src/login-path-retry.ts';
import { markPathTimedOut, pathTimedOut } from '#src/owner.ts';

const wait = () => new Promise((resolve) => setTimeout(resolve, 25));
const running = true;
const stopped = false;
const marked = () => {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'login-path-'));
  markPathTimedOut(home, { timedOut: true });
  return home;
};

test('one probe retries after timeout and sends the answer to both homes', async (t) => {
  const homes = [marked(), marked()];
  t.after(() => homes.forEach((home) => fs.rmSync(home, { recursive: true, force: true })));
  let asks = 0;
  const sent: string[] = [];
  const retry = new LoginPathRetry({
    ask: async () => (++asks === 1 ? undefined : '/shell/bin'),
    send: async (home, value) => {
      sent.push(`${home}:${value}`);
      return 'accepted';
    },
    delay: 5,
  });
  t.after(() => retry.close());
  homes.forEach((home) => retry.update(home, running));
  await wait();
  assert.equal(asks, 2);
  assert.deepEqual(sent.sort(), homes.map((home) => `${home}:/shell/bin`).sort());
  assert.ok(homes.every((home) => !pathTimedOut(home)));
});

test('a dropped connection retries, while a refusal waits for a daemon restart', async (t) => {
  const home = marked();
  t.after(() => fs.rmSync(home, { recursive: true, force: true }));
  let calls = 0;
  const retry = new LoginPathRetry({
    ask: async () => '/shell/bin',
    send: async () => {
      calls++;
      return calls === 1 ? 'disconnected' : calls === 2 ? 'refused' : 'accepted';
    },
    delay: 5,
  });
  t.after(() => retry.close());
  retry.update(home, running);
  await wait();
  assert.equal(calls, 2);
  assert.equal(pathTimedOut(home), true);
  retry.update(home, stopped);
  retry.update(home, running);
  await wait();
  assert.equal(calls, 3);
  assert.equal(pathTimedOut(home), false);
});

test('a replacement socket retries a refusal even when running state did not change', async (t) => {
  const home = marked();
  t.after(() => fs.rmSync(home, { recursive: true, force: true }));
  const socket = path.join(home, 'daemon.sock');
  fs.writeFileSync(socket, 'first');
  let calls = 0;
  const retry = new LoginPathRetry({ ask: async () => '/bin', send: async () => (++calls === 1 ? 'refused' : 'accepted'), delay: 5 });
  t.after(() => retry.close());
  retry.update(home, running);
  await wait();
  assert.equal(calls, 1);
  fs.unlinkSync(socket);
  fs.writeFileSync(socket, 'second');
  await wait();
  assert.equal(calls, 2);
  assert.equal(pathTimedOut(home), false);
});

test('closing during a shell probe leaves the marker and sends nothing', async (t) => {
  const home = marked();
  t.after(() => fs.rmSync(home, { recursive: true, force: true }));
  let answer: (path: string) => void = () => {};
  let sent = false;
  const retry = new LoginPathRetry({
    ask: () =>
      new Promise((resolve) => {
        answer = resolve;
      }),
    send: async () => {
      sent = true;
      return 'accepted';
    },
    delay: 5,
  });
  retry.update(home, running);
  await wait();
  retry.close();
  answer('/bin');
  await wait();
  assert.equal(sent, false);
  assert.equal(pathTimedOut(home), true);
});
