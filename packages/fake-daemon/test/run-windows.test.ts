import { test } from 'node:test';
import assert from 'node:assert/strict';
import { toBase64, type ByteEvent } from '@handline/client';
import type { CommandRun, Proposal } from '@handline/contract';
import { setup, until } from '#src/helpers.ts';
import { proposalRun, windowRun } from '#src/runwindows.ts';
import { applySeeds } from '#src/seeds.ts';

test('the seeded run windows attach in bytes with their run: running, done, failed and stopped, each with its proposal', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'proposals');
  await client.start();
  const runs = new Map<number, unknown>();
  for (const id of [914, 911, 912, 926]) {
    const terminal = daemon.script.proposals.find(id).run!.terminal!;
    const snap = await client.call('terminal.attach', { terminal, format: 'bytes' });
    if (snap.format === 'bytes') runs.set(id, snap.run);
  }
  const of = (id: number) => runs.get(id) as { state: string; exit?: number; proposal: number; ended_at?: string };
  assert.deepEqual(
    [914, 911, 912, 926].map((id) => [of(id).state, of(id).exit, of(id).proposal, !!of(id).ended_at]),
    [
      ['running', undefined, 914, false],
      ['done', 0, 911, true],
      ['failed', 1, 912, true],
      ['stopped', undefined, 926, true],
    ],
  );
  client.close();
});

test('a run window carries the removed device, an unnamed one as an empty string, and no field otherwise', () => {
  const at = '2027-01-01T00:00:00.000Z';
  const block = { block: 'b', state: 'stopped', started_at: at } as CommandRun;
  const run = { command: 'pnpm dev', cwd: '/work', risks: [], secrets: [], state: 'stopped' };
  for (const removed_device of ['Mac mini', '', undefined]) {
    const stopped = removed_device === undefined ? {} : { removed_device };
    const converted = [
      windowRun({ ...block, ...stopped }),
      proposalRun({ id: 1, run: { ...run, ...stopped } } as unknown as Proposal, at)!,
    ];
    for (const window of converted) {
      assert.equal('removed_device' in window, removed_device !== undefined);
      assert.equal(window.removed_device, removed_device);
    }
  }
});

test('a run pane streams styled rows to its holders, also after reconnect, and detaches when the last leaves', async (t) => {
  const { daemon, client, net } = setup({ client: 'ios' });
  t.after(() => client.close());
  applySeeds(daemon, 'proposals');
  await client.start();
  const handle = daemon.script.proposals.find(914).run!.terminal!;
  const [first, second] = await Promise.all([client.attachTerminalPane(handle), client.attachTerminalPane(handle)]);
  assert.equal(first, second);
  assert.equal(second.terminal, handle);
  assert.equal(second.format, 'styled');
  await client.detachTerminalPane(handle);
  await client.sendTerminalInput(handle, '한글\r');
  await until(() => second.lines().some((row) => row.text.includes('한글')), 'live frame');

  net.down = true;
  daemon.dropConnections();
  await until(() => client.state === 'reconnecting');
  await assert.rejects(client.sendTerminalInput(handle, 'not queued'), { code: 'transport' });
  net.down = false;
  await until(() => client.state === 'open');
  await client.sendTerminalInput(handle, 'again\r');
  await until(() => second.text().some((line) => line.includes('again')), 'frame after reconnect');
  assert.ok(!second.text().some((line) => line.includes('not queued')));

  await client.detachTerminalPane(handle);
  await client.sendTerminalInput(handle, 'detached\r');
  assert.ok(!second.text().some((line) => line.includes('detached')));
});

test('closing a run pane offline leaves its replacement attached after reconnect', async (t) => {
  const { daemon, client, net } = setup({ client: 'ios' });
  t.after(() => client.close());
  applySeeds(daemon, 'proposals');
  await client.start();
  const handle = daemon.script.proposals.find(914).run!.terminal!;
  await client.attachTerminalPane(handle);
  net.down = true;
  daemon.dropConnections();
  await until(() => client.state === 'reconnecting');
  const closed = client.detachTerminalPane(handle);
  const opened = new Promise<Awaited<ReturnType<typeof client.attachTerminalPane>>>((resolve, reject) => {
    const off = client.onState((state) => {
      if (state !== 'open') return;
      off();
      void client.attachTerminalPane(handle).then(resolve, reject);
    });
  });
  net.down = false;
  const [, view] = await Promise.all([closed, opened]);
  await client.sendTerminalInput(handle, 'replacement\r');
  await until(() => view.text().some((line) => line.includes('replacement')), 'replacement remains attached');
});

test("a ! command's window is sent a run notice when its command ends, and an agent's terminal carries no run", async () => {
  const { daemon, client } = setup();
  await client.start();
  const agent = [...daemon.sessions.keys()][0];
  const own = await client.call('terminal.attach', { agent, format: 'bytes' });
  assert.equal(own.format === 'bytes' && own.run, null);
  const sent = await client.call('chat.send', { agent, body: '!make test', request_id: 'b1' });
  const { view } = await client.bytes.openPane(sent.terminal!, () => {});
  assert.equal(view.run?.state, 'running');
  daemon.settle();
  await until(() => view.run?.state === 'done');
  assert.equal(view.run?.exit, 0);
  assert.equal(view.closed, false, 'a run window stays after its command ended');
  client.close();
});

test('a plain shell that exits, or one shell.close closes, sends closed and no longer attaches', async () => {
  const { client } = setup();
  await client.start();
  for (const how of ['exit', 'close'] as const) {
    const { terminal } = await client.call('shell.open', {});
    const events: ByteEvent[] = [];
    const { view } = await client.bytes.openPane(terminal, (e) => events.push(e));
    assert.equal(view.run, null);
    if (how === 'exit') await client.call('terminal.input', { terminal, data: toBase64(new TextEncoder().encode('exit\r')) });
    else await client.call('shell.close', { terminal });
    await until(() => view.closed);
    await assert.rejects(client.call('terminal.attach', { terminal, format: 'bytes' }), {
      code: 'not_found',
      data: { code: 'not_found', what: 'terminal', name: terminal },
    });
  }
  client.close();
});

test('attach refuses an unknown runner terminal when its host cannot confirm it is missing', async (t) => {
  const { client } = setup();
  t.after(() => client.close());
  await client.start();
  await assert.rejects(client.call('terminal.attach', { terminal: 'unknown-runner:%9', format: 'bytes' }), {
    code: 'refused',
    data: { code: 'refused', gate: 'state', reason: 'the terminal host could not be reached' },
  });
});

test('attach rejects invalid parameters before checking whether the terminal exists', async (t) => {
  const { daemon, client } = setup();
  t.after(() => client.close());
  await client.start();
  const agent = [...daemon.sessions.keys()][0];
  await assert.rejects(client.call('terminal.attach', { terminal: '' }), { code: 'bad_request' });
  await assert.rejects(client.call('terminal.attach', { agent, terminal: 'unknown-runner:%9' }), { code: 'bad_request' });
});

test("closing a running proposal's window without stop keeps it running; stop ends it", async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'proposals');
  await client.start();
  const terminal = daemon.script.proposals.find(914).run!.terminal!;
  await client.call('shell.close', { terminal, request_id: 'c1' });
  const kept = await client.call('terminal.attach', { terminal, format: 'bytes' });
  assert.equal(kept.format === 'bytes' && kept.run?.state, 'running');
  await client.call('shell.close', { terminal, stop: true, request_id: 'c2' });
  assert.equal(daemon.script.proposals.find(914).run!.state, 'stopped');
  await assert.rejects(client.call('terminal.attach', { terminal, format: 'bytes' }));
  client.close();
});
