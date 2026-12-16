// Node only (Electron main, tests, tools): the daemon's Unix socket, one JSON object per line.
import net from 'node:net';
import { LineSplitter, onGiveUp, type Transport } from '@handline/client';

export function wrapSocket(sock: net.Socket): Transport {
  const split = new LineSplitter();
  const t: Transport = {
    onmessage: null,
    onclose: null,
    send: (m) => {
      sock.write(m + '\n');
    },
    sent: (m) => new Promise((ok, fail) => sock.write(m + '\n', (e) => (e ? fail(e) : ok()))),
    close: () => {
      sock.destroy();
    },
  };
  sock.setEncoding('utf8');
  sock.on('data', (d: string) => {
    for (const line of split.push(d)) t.onmessage?.(line);
  });
  sock.on('close', () => t.onclose?.());
  sock.on('error', () => {});
  return t;
}

/** A Unix socket path, or a TCP port on localhost. `signal` gives it up while it connects. */
export function unixSocketTransport(target: string | number, signal?: AbortSignal): Promise<Transport> {
  if (signal?.aborted) return Promise.reject(new Error(`gave up on ${target}`));
  return new Promise((resolve, reject) => {
    const sock = typeof target === 'number' ? net.createConnection(target, '127.0.0.1') : net.createConnection(target);
    const off = onGiveUp(signal, () => {
      sock.destroy();
      reject(new Error(`gave up on ${target}`));
    });
    sock.once('connect', () => {
      off();
      resolve(wrapSocket(sock));
    });
    sock.once('error', (e) => {
      off();
      reject(e);
    });
  });
}
