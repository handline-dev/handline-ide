import { after, test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import { freeByConnecting, keepPorts } from '#src/ports.ts';

const made: string[] = [];
const folder = () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'ports-'));
  made.push(dir);
  return dir;
};
const remove = (d: string) => fs.rmSync(d, { recursive: true, force: true });
after(() => made.forEach(remove));
const takes = (taken: number[]) => (c: number[]) => c.filter((p) => !taken.includes(p));

test('a new data folder takes the first port of each range when free, and keeps it', () => {
  const home = folder();
  assert.deepEqual(keepPorts(home, takes([])), { listen: 7443, web: 17443 });
  assert.deepEqual(keepPorts(home, takes([7443, 17443])), { listen: 7443, web: 17443 }); // kept, not moved though taken now
});

test('a second data folder takes the next free ports', () => {
  assert.deepEqual(keepPorts(folder(), takes([7443, 7444, 17443])), { listen: 7445, web: 17444 });
});

test('a folder already in use keeps the first pair even while its own old daemon holds it', () => {
  const home = folder();
  fs.writeFileSync(path.join(home, 'db.sqlite'), '');
  assert.deepEqual(keepPorts(home, takes([7443, 17443])), { listen: 7443, web: 17443 });
});

test('freeByConnecting leaves out a port something listens on', async () => {
  const server = net.createServer();
  await new Promise<void>((r) => server.listen(0, '127.0.0.1', r));
  const { port } = server.address() as net.AddressInfo;
  try {
    assert.ok(!freeByConnecting([port]).includes(port));
  } finally {
    server.close();
  }
});
