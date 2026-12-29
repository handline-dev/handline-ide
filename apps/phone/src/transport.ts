// The client package's Transport over the native module: Go carries each message to the master, at its door or over the relay.
import type { Transport } from '@handline/client';
import { saidBy } from '#src/clusters.ts';
import type { LinkWay, NativeLink } from '#src/native.ts';

type Open = Transport & { early: string[] };
type Route = { conn: number; cluster: string; way: LinkWay };

/** Go's words for a dial no address answered, with no relay to try (go/mobile/phone/dial.go). */
const NO_WAY = 'not reachable on this network';

/** The connection for a DaemonClient and the route of the latest live link. Make one per app. */
export function transportOver(link: NativeLink) {
  const open = new Map<number, Open>();
  const ended = new Set<number>(); // closed before `connect` answered with them
  const listeners = new Set<() => void>();
  let route: Route | null = null;
  let latestTry = 0;
  let noWay: string | null = null; // the cluster the latest dial found no way to
  const told = () => {
    for (const listen of listeners) listen();
  };
  const setRoute = (next: Route | null) => {
    route = next;
    told();
  };
  const setNoWay = (next: string | null) => {
    if (noWay === next) return;
    noWay = next;
    told();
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
    const { conn, way } = await link.connect(cluster).catch((e: unknown) => {
      // A dial given up on says nothing, and a phone with no network is not told of this one.
      if (attempt === latestTry && !signal?.aborted) setNoWay(saidBy(e) === NO_WAY && link.networkAvailable() !== false ? cluster : null);
      throw e;
    });
    setNoWay(null);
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
    noWay: () => noWay,
    subscribe: (listen: () => void) => {
      listeners.add(listen);
      return () => void listeners.delete(listen);
    },
  };
}
