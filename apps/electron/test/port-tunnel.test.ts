import { test } from 'node:test';
import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import net from 'node:net';
import { openDoor } from '#src/port-tunnel.ts';

// A door whose first message comes in the same packet as its handshake answer, as a master on another Mac sends a page's first
// command: the caller, which listens only once openDoor's promise settles, still gets it.
test('a message sent with the handshake answer waits for the caller that listens after openDoor', async (t) => {
  const socks: net.Socket[] = [];
  const server = net.createServer((sock) => {
    socks.push(sock);
    sock.once('data', (req) => {
      const key = /sec-websocket-key: *(?<key>\S+)/i.exec(req.toString())?.groups?.key ?? '';
      const accept = crypto
        .createHash('sha1')
        .update(key + '258EAFA5-E914-47DA-95CA-C5AB0DC85B11')
        .digest('base64');
      const body = Buffer.from('{"id":1,"method":"Page.enable"}');
      const head = `HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: ${accept}\r\n\r\n`;
      sock.write(Buffer.concat([Buffer.from(head), Buffer.from([0x81, body.length]), body]));
    });
  });
  t.after(() => {
    for (const s of socks) s.destroy();
    server.close();
  });
  await new Promise<void>((r) => server.listen(0, '127.0.0.1', r));
  const { port } = server.address() as net.AddressInfo;
  const ws = await openDoor({ host: `127.0.0.1:${port}`, fp: '', token: 't' }, '/webtab?back=x');
  await new Promise((r) => setTimeout(r, 50));
  const got = new Promise<string>((r) => ws.once('message', (m) => r(m.toString())));
  ws.resume();
  assert.equal(await Promise.race([got, new Promise((r) => setTimeout(() => r('nothing'), 1000))]), '{"id":1,"method":"Page.enable"}');
  ws.terminate();
});
