// The client package's Transport over the native module: Go carries each message to the master, at its door or over the relay.
import type { Transport } from '@handline/client';
import type { LinkWay, NativeLink } from '#src/native.ts';

type Open = Transport & { early: string[] };
type Route = { conn: number; cluster: string; way: LinkWay };

/** The connection for a DaemonClient and the route of the latest live link. Make one per app. */
export function transportOver(link: NativeLink) {
  const open = new Map<number, Open>();
  const ended = new Set<number>(); // closed before `connect` answered with them
  const listeners = new Set<() => void>();
  let route: Route | null = null;
  let latestTry = 0;
  const setRoute = (next: Route | null) => {
    route = next;
    for (const listen of listeners) listen();
  };
  const clearRoute = (conn: number) => {
    if (route?.conn === conn) setRoute(null);
  };
  link.addListener('message', ({ conn, data }) => {
    const t = open.get(conn);
    if (t?.onmessage) t.onmessage(data);
    else t?.early.push(data);
  });
  link.addListener('closed', ({ conn }) => {
    const t = open.get(conn);
    if (!t) return void ended.add(conn);
    open.delete(conn);
    clearRoute(conn);
    t.onclose?.();
  });
  const connect = async (cluster: string, signal?: AbortSignal): Promise<Transport> => {
    const attempt = ++latestTry;
    const { conn, way } = await link.connect(cluster);
    if (ended.delete(conn)) throw new Error('the connection ended');
    let handler: Transport['onmessage'] = null;
    const t: Open = {
      early: [],
      send: (m) => void link.send(conn, m).catch(() => undefined), // an ended connection is said by `closed`
      sent: (m) => link.send(conn, m),
      close: () => {
        clearRoute(conn);
        link.close(conn);
      },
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
    if (attempt === latestTry && !signal?.aborted) setRoute({ conn, cluster, way });
    return t;
  };
  return {
    connect,
    snapshot: () => route,
    subscribe: (listen: () => void) => {
      listeners.add(listen);
      return () => void listeners.delete(listen);
    },
  };
}
