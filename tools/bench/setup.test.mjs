import assert from 'node:assert/strict';
import { test } from 'node:test';
import { checkMovedDoor } from './setup.mjs';

test('the moved-door check verifies the record and the route, and reports dial errors', async () => {
  const door = { addr: '[::1]:1234', fp: '' };
  let log = `runner: linked to the main computer at ${door.addr}`;
  let dialed = false;
  const owner = { name: 'Laptop', daemonLog: () => log, async local(_command, mode) {
    if (mode === '--dial') { dialed = true; return JSON.stringify({ ...door, error: 'connection refused' }); }
    return JSON.stringify(door);
  } };
  const mini = { name: 'Mini' };
  await checkMovedDoor(owner, mini, { logOffset: 0, door }, { waitMs: 0 });
  assert.equal(dialed, false);
  log = 'runner: linked to the main computer over the relay';
  await assert.rejects(checkMovedDoor(owner, mini, { logOffset: 0, door }, { waitMs: 0 }), /connection refused/);
  assert.equal(dialed, true);
});

test('a pinned door and a connected punched path count as direct', async () => {
  const door = { addr: '[::1]:1234', fp: '' };
  let log = 'runner: linked to the main computer on a direct path';
  const owner = { name: 'Laptop', daemonLog: () => log, node: async () => 'laptop', local: async () => JSON.stringify(door),
    rpc: async () => ({ master: { id: 'mini' }, nodes: [{ id: 'laptop', online: true }] }) };
  const mini = { name: 'Mini', node: async () => 'mini' };
  await checkMovedDoor(owner, mini, { logOffset: 0, door }, { waitMs: 0 });
  log += '\nrunner: the link to the main computer at x ended: lost';
  await assert.rejects(checkMovedDoor(owner, mini, { logOffset: 0, door }, { waitMs: 0 }), /stayed off/);
});
