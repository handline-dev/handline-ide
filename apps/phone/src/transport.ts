// The client package's Transport over the native module: Go carries each message to the master, at its door or over the relay.
import type { Transport } from '@handline/client';
import type { NativeLink } from '#src/native.ts';

type Open = Transport & { early: string[] };

/** `connect` of a cluster for a DaemonClient over `link`, whose events it listens to for good: make one per app. */
export function transportOver(link: NativeLink): (cluster: string) => Promise<Transport> {
  const open = new Map<number, Open>();
  const ended = new Set<number>(); // closed before `connect` answered with them
  link.addListener('message', ({ conn, data }) => {
    const t = open.get(conn);
    if (t?.onmessage) t.onmessage(data);
    else t?.early.push(data);
  });
  link.addListener('closed', ({ conn }) => {
    const t = open.get(conn);
    if (!t) return void ended.add(conn);
    open.delete(conn);
    t.onclose?.();
  });
  return async (cluster) => {
    const conn = await link.connect(cluster);
    if (ended.delete(conn)) throw new Error('the connection ended');
    let handler: Transport['onmessage'] = null;
    const t: Open = {
      early: [],
      send: (m) => void link.send(conn, m).catch(() => undefined), // an ended connection is said by `closed`
      sent: (m) => link.send(conn, m),
      close: () => link.close(conn),
      get onmessage() {
        return handler;
      },
      set onmessage(f) {
        handler = f;
        if (f) for (const m of t.early.splice(0)) f(m);
      },
      onclose: null,
    };
    open.set(conn, t);
    return t;
  };
}
