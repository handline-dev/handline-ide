import { after, test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { DaemonClient, Served, memoryPair } from '@handline/client';
import { serveAppState } from '#src/app-state.ts';
import { UpdateFlow } from '#src/update-flow.ts';
import { ChannelPick } from '#src/channel-pick.ts';
import { SettingsFile } from '#src/mode.ts';

/** A fake daemon: answers each call, keeps the app.state params, and can ask the app (a request with a string id); onAnswer runs as
 * each answer of the app arrives. */
function fakeDaemon(onAnswer: () => void = () => undefined) {
  const states: unknown[] = [];
  const answers = new Map<string, (r: Record<string, unknown>) => void>();
  let ask: (method: string, params: unknown) => Promise<Record<string, unknown>> = async () => ({});
  const client = new DaemonClient({
    client: 'electron',
    reconnect: false,
    connect: async () => {
      const [c, s] = memoryPair();
      s.onmessage = (m) => {
        const msg = JSON.parse(m);
        if (typeof msg.id === 'string') {
          onAnswer();
          return answers.get(msg.id)?.(msg);
        }
        if (msg.method === 'app.state') states.push(msg.params);
        s.send(JSON.stringify({ jsonrpc: '2.0', id: msg.id, result: { protocol: 1, min_client: 0 } }));
      };
      let n = 0;
      ask = (method, params) =>
        new Promise((ok) => {
          const id = `d${++n}`;
          answers.set(id, ok);
          s.send(JSON.stringify({ jsonrpc: '2.0', id, method, params }));
        });
      return c;
    },
  });
  return { client, states, ask: (m: string, p: unknown) => ask(m, p) };
}

const settle = () => new Promise((r) => setTimeout(r, 20));

/** A channel pick kept in a settings file of its own; own null is a build that reads no updates. */
function pickIn(own: 'stable' | null = 'stable') {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'pick-'));
  after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const file = new SettingsFile(path.join(dir, 'settings.json'));
  return { file, channel: new ChannelPick(file, file.read(), own) };
}

test('the app says its version and ready one at connect and when the ready one changes; it installs the ready version once its answer is written, and another at once from its channel', async () => {
  let restarts = 0;
  let looks = 0;
  let found: 'installing' | 'none' | 'failed' | null = 'installing';
  const atAnswer: number[] = [];
  const d = fakeDaemon(() => atAnswer.push(restarts));
  const flow = new UpdateFlow();
  serveAppState(d.client, {
    version: '0.42.1',
    flow,
    channel: pickIn().channel,
    look: async () => {
      looks++;
      return found;
    },
  });
  await d.client.start();
  await settle();
  flow.ready({ restart: () => restarts++, version: '0.43.0' });
  flow.ready({ restart: () => restarts++, version: '0.43.0' }); // no change: told once
  await settle();
  assert.deepEqual(d.states, [
    { version: '0.42.1', ready: '', channel: 'stable', own: 'stable' },
    { version: '0.42.1', ready: '0.43.0', channel: 'stable', own: 'stable' },
  ]);
  const other = await d.ask('app.update', { version: '0.44.0' });
  assert.deepEqual(other.result, { installing: true });
  assert.equal(looks, 1, 'a version not ready here has the app install from its channel now');
  found = 'none';
  const none = await d.ask('app.update', { version: '0.44.0' });
  assert.match(String((none.error as { message: string }).message), /no newer version than 0\.42\.1/);
  found = 'failed';
  const failed = await d.ask('app.update', { version: '0.44.0' });
  assert.match(String((failed.error as { message: string }).message), /could not be read/);
  found = null;
  const early = await d.ask('app.update', { version: '0.44.0' });
  assert.match(String((early.error as { message: string }).message), /has not started/);
  assert.equal(restarts, 0);
  const right = await d.ask('app.update', { version: '0.43.0' });
  assert.deepEqual(right.result, {});
  await settle();
  assert.deepEqual(atAnswer, [0, 0, 0, 0, 0], 'each answer arrived before any restart');
  assert.equal(restarts, 1, 'the restart follows the written answer');
  const unknown = await d.ask('app.other', {});
  assert.equal((unknown.error as { data: { code: string } }).data.code, 'not_found');
  d.client.close();
});

test("a channel the daemon sets (setting.set's app.set_channel) is kept, is what the update reads, and is told back", async () => {
  const d = fakeDaemon();
  const { file, channel } = pickIn();
  serveAppState(d.client, { version: '0.42.1', flow: new UpdateFlow(), channel, look: async () => null });
  await d.client.start();
  await settle();
  const set = await d.ask('app.set_channel', { channel: 'nightly' });
  assert.deepEqual(set.result, { channel: 'nightly' });
  assert.equal(channel.picked(), 'nightly', 'startPkgUpdate reads picked()');
  assert.equal(file.read().updateChannel, 'nightly');
  const reset = await d.ask('app.set_channel', { channel: null });
  assert.deepEqual(reset.result, { channel: 'stable' });
  assert.equal(channel.picked(), undefined);
  assert.equal(file.read().updateChannel, undefined);
  const bad = await d.ask('app.set_channel', { channel: 'beta' });
  assert.match(String((bad.error as { message: string }).message), /stable, nightly or canary/);
  await settle();
  assert.deepEqual(
    d.states.map((s) => (s as { channel: string }).channel),
    ['stable', 'nightly', 'stable'],
  );
  d.client.close();

  const checkout = fakeDaemon();
  serveAppState(checkout.client, { version: '0.42.1', flow: new UpdateFlow(), channel: pickIn(null).channel, look: async () => null });
  await checkout.client.start();
  await settle();
  const none = await checkout.ask('app.set_channel', { channel: 'nightly' });
  assert.match(String((none.error as { message: string }).message), /reads no updates/);
  const noUpdate = await checkout.ask('app.update', { version: '0.43.0' });
  assert.match(String((noUpdate.error as { message: string }).message), /reads no updates/);
  assert.deepEqual(checkout.states, [{ version: '0.42.1', ready: '', channel: '', own: '' }]);
  checkout.client.close();
});

test('a served step runs only after its answer is written: not when the write fails, nor when the handler throws after leaving it', async () => {
  const served = new Served();
  let ran = 0;
  served.set('go', (_p, after) => void after(() => ran++));
  served.set('no', (_p, after) => {
    after(() => ran++);
    throw new Error('no');
  });
  await served.answer({ id: 1, method: 'go' }, () => Promise.reject(new Error('gone')));
  const lines: string[] = [];
  await served.answer({ id: 2, method: 'no' }, (l) => void lines.push(l));
  await settle();
  assert.equal(ran, 0);
  assert.match(lines[0], /"refused"/);
  await served.answer({ id: 3, method: 'go' }, async () => undefined);
  await settle();
  assert.equal(ran, 1);
});
