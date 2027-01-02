// One TCP connection to a server on a cluster's machine, through its master's door: /port carries it over a WebSocket of binary frames.
import crypto from 'node:crypto';
import net from 'node:net';
import tls from 'node:tls';
import type { Duplex } from 'node:stream';
import { createWebSocketStream, WebSocket } from 'ws';
import { isPrivateLinkHost } from '@handline/client';

/** A master's door: host:port, the certificate's fingerprint ('' for a plain loopback or Tailscale door), and the device token it takes. */
export interface PortDoor {
  host: string;
  fp: string;
  token: string;
}

const OPEN_MS = 10_000;
const normalize = (fp: string) => fp.replace(/[^0-9a-f]/gi, '').toLowerCase();

/** A TLS socket whose certificate is the pinned one, before a byte of the request (the token) is sent. */
function pinned(host: string, fp: string): Promise<tls.TLSSocket> {
  const u = new URL(`https://${host}`);
  return new Promise((resolve, reject) => {
    const sock = tls.connect({
      host: u.hostname,
      port: Number(u.port || 443),
      servername: net.isIP(u.hostname) ? undefined : u.hostname,
      rejectUnauthorized: false,
      minVersion: 'TLSv1.3',
      timeout: OPEN_MS,
    });
    sock.once('timeout', () => sock.destroy(new Error(`${host} did not answer`)));
    sock.once('error', reject);
    sock.once('secureConnect', () => {
      const raw = sock.getPeerCertificate()?.raw;
      const got = raw ? crypto.createHash('sha256').update(raw).digest('hex') : '';
      if (got === normalize(fp)) {
        sock.setTimeout(0);
        return resolve(sock);
      }
      sock.destroy();
      reject(new Error(`the certificate of ${host} is not the one it connected with before`));
    });
  });
}

/** Opens a WebSocket to `path` (with its query) on `door`, the token in Authorization; rejects with the door's one-line reason when
 * it refuses. It comes paused: a message the door sends with its handshake answer, as a master on another Mac does, would otherwise
 * be emitted before the caller listens, so the caller resumes it once it does. */
export async function openDoor(door: PortDoor, path: string): Promise<WebSocket> {
  if (!door.fp && !isPrivateLinkHost(door.host)) throw new Error(`${door.host} has no pinned certificate`);
  const url = `${door.fp ? 'wss' : 'ws'}://${door.host}${path}`;
  const sock = door.fp ? await pinned(door.host, door.fp) : null;
  const ws = new WebSocket(url, {
    headers: { Authorization: `Bearer ${door.token}` },
    perMessageDeflate: false,
    handshakeTimeout: OPEN_MS,
    ...(sock ? { createConnection: () => sock } : {}),
  });
  await new Promise<void>((resolve, reject) => {
    ws.once('open', () => {
      ws.pause();
      resolve();
    });
    ws.once('error', reject);
    ws.once('unexpected-response', (_req, res) => {
      let body = '';
      res.on('data', (c: Buffer) => (body += c.toString()));
      res.on('end', () => reject(new Error(`${res.statusCode}: ${body.trim()}`)));
      res.on('error', reject);
    });
  }).catch((e: unknown) => {
    ws.terminate();
    sock?.destroy();
    throw e;
  });
  return ws;
}

/** Opens `port` on machine `node` through `door`; rejects with the door's one-line reason when it refuses. */
export async function openPort(door: PortDoor, node: string, port: number): Promise<Duplex> {
  const ws = await openDoor(door, `/port?${new URLSearchParams({ node, port: String(port) })}`);
  ws.binaryType = 'nodebuffer';
  return createWebSocketStream(ws);
}

/** Opens only the listener recorded for this running tree. */
export async function openRunning(door: PortDoor, target: { id: string; address: string; port: number }): Promise<Duplex> {
  const ws = await openDoor(door, `/running?${new URLSearchParams({ id: target.id, address: target.address, port: String(target.port) })}`);
  ws.binaryType = 'nodebuffer';
  return createWebSocketStream(ws);
}
