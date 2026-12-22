import type { Cluster } from '#src/clusters.ts';
import type { LinkWay, NativeLink } from '#src/native.ts';

type Listener = (e: never) => void;

/** The native module without Go: connections are numbered from 1, and a test emits the events. */
export function fakeLink() {
  const on = new Map<string, Set<Listener>>();
  let conns = 0;
  const link = {
    list: [] as Cluster[],
    joined: [] as string[],
    way: 'direct' as LinkWay,
    emit(event: string, e: object) {
      for (const fn of on.get(event) ?? []) fn(e as never);
    },
    clusters: () => Promise.resolve(JSON.stringify(link.list)),
    join: (l: string) => {
      link.joined.push(l);
      return Promise.resolve('new');
    },
    inviteSignIn: () => Promise.resolve(''),
    inviteJoin: (l: string, name: string) => {
      link.joined.push(`${l} as ${name}`);
      return Promise.resolve('new');
    },
    inviteDecline: () => Promise.resolve(),
    pick: () => Promise.resolve(),
    leave: () => Promise.resolve(true),
    connect: () => Promise.resolve({ conn: ++conns, way: link.way }),
    networkAvailable: () => true,
    send: () => Promise.resolve(),
    close: () => undefined,
    askNotices: () => Promise.resolve('granted' as const),
    noticeLeave: () => Promise.resolve('granted' as const),
    openedNotice: () => null,
    addListener(event: string, fn: Listener) {
      on.set(event, (on.get(event) ?? new Set()).add(fn));
      return { remove: () => void on.get(event)?.delete(fn) };
    },
  };
  return link satisfies NativeLink;
}
