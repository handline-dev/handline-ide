// A SOCKS5 listener on 127.0.0.1 that a machine's web session sends its loopback addresses to: each CONNECT is opened with `dial`
// (a tunnel through the master's door), whatever host it names, since only loopback addresses reach it. No login: Chromium has none.
import net from 'node:net';
import type { Duplex } from 'node:stream';

const VER = 5;
const REPLY = { ok: 0, refused: 5, command: 7 } as const;

/** The reply to a CONNECT: no bound address to tell. */
const reply = (code: number) => Buffer.from([VER, code, 0, 1, 0, 0, 0, 0, 0, 0]);

/** The port a CONNECT request names, null while it has not all arrived; -1 for a request that is not a CONNECT this takes. */
export function connectPort(b: Buffer): number | null {
  if (b.length < 5) return null;
  if (b[0] !== VER || b[1] !== 1) return -1;
  const len = b[3] === 1 ? 4 : b[3] === 4 ? 16 : b[3] === 3 ? 1 + b[4] : -1;
  if (len < 0) return -1;
  if (b.length < 4 + len + 2) return null;
  return b.readUInt16BE(4 + len);
}

/** The bytes of the greeting (version, methods), null while it has not all arrived; it must offer no-login. */
function greeted(b: Buffer): { ok: boolean; rest: Buffer } | null {
  if (b.length < 2 || b.length < 2 + b[1]) return null;
  const ok = b[0] === VER && b.subarray(2, 2 + b[1]).includes(0);
  return { ok, rest: b.subarray(2 + b[1]) };
}

export interface Socks {
  port: number;
  close(): void;
}

/** Listens on a free loopback port; each connection's CONNECT is handed to `dial`, and a refusal answers it with a failure. */
export function listenSocks(dial: (port: number) => Promise<Duplex>): Promise<Socks> {
  const open = new Set<net.Socket>();
  const server = net.createServer((c) => {
    open.add(c);
    c.once('close', () => open.delete(c));
    c.on('error', () => c.destroy());
    serve(c, dial);
  });
  return new Promise((resolve, reject) => {
    server.once('error', reject);
    server.listen(0, '127.0.0.1', () => {
      const port = (server.address() as net.AddressInfo).port;
      resolve({
        port,
        close: () => {
          server.close();
          for (const c of open) c.destroy();
        },
      });
    });
  });
}

function serve(c: net.Socket, dial: (port: number) => Promise<Duplex>): void {
  let buf: Buffer = Buffer.alloc(0);
  let stage: 'greet' | 'connect' | 'done' = 'greet';
  const take = (d: Buffer) => {
    buf = Buffer.concat([buf, d]);
    if (stage === 'greet') {
      const g = greeted(buf);
      if (!g) return;
      if (!g.ok) return void c.end(Buffer.from([VER, 0xff]));
      c.write(Buffer.from([VER, 0]));
      buf = g.rest;
      stage = 'connect';
    }
    if (stage !== 'connect') return;
    const port = connectPort(buf);
    if (port === null) return;
    stage = 'done';
    c.off('data', take);
    if (port < 1) return void c.end(reply(REPLY.command));
    c.pause(); // a client sends nothing more before the reply
    dial(port).then(
      (up) => pipe(c, up),
      () => void c.end(reply(REPLY.refused)),
    );
  };
  c.on('data', take);
}

function pipe(c: net.Socket, up: Duplex): void {
  if (c.destroyed) return void up.destroy();
  c.write(reply(REPLY.ok));
  const end = () => {
    c.destroy();
    up.destroy();
  };
  up.on('error', end);
  up.on('close', end);
  c.on('close', end);
  c.pipe(up);
  up.pipe(c);
  c.resume();
}
