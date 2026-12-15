// The client package's Transport over the native module: the Go client carries each message to the master, direct or over the relay.
import type { Transport } from '@handline/client';
import { Link } from '../modules/handline-link';

type Open = Transport & { buffered: string[] };
const open = new Map<number, Open>();

Link.addListener('message', ({ conn, data }) => {
  const t = open.get(conn);
  if (!t) return;
  if (t.onmessage) t.onmessage(data);
  else t.buffered.push(data);
});
Link.addListener('closed', ({ conn }) => {
  const t = open.get(conn);
  open.delete(conn);
  t?.onclose?.();
});

/** The way the newest connection went: direct or relay. */
export let lastWay = '';

export async function connectNative(): Promise<Transport> {
  const [id, way] = (await Link.connect()).split(' ');
  const conn = Number(id);
  lastWay = way ?? '';
  let handler: ((m: string) => void) | null = null;
  const t: Open = {
    buffered: [],
    send: (m) => void Link.send(conn, m).catch(() => undefined),
    sent: (m) => Link.send(conn, m),
    close: () => Link.close(conn),
    get onmessage() {
      return handler;
    },
    set onmessage(f) {
      handler = f;
      if (f) for (const m of t.buffered.splice(0)) f(m);
    },
    onclose: null,
  };
  open.set(conn, t);
  return t;
}
