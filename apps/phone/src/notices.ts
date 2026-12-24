// What a pressed notice opens: its screen, in the cluster it came from.
import { useEffect } from 'react';
import { Link } from '#link';
import type { NoticeTap } from '#src/native.ts';
import { nav, type Screens } from '#src/shell/nav.ts';
import { clusters } from '#src/shell/session.ts';

type Opened = { [K in keyof Screens]: [K, Screens[K]] }[keyof Screens];

/** The screen a notice opens; null for one that opens the app only (a machine, a comment named by its own id). */
export function screenOf(tap: NoticeTap): Opened | null {
  switch (tap.kind) {
    case 'task':
      return Number(tap.id) > 0 ? ['Task', { task: Number(tap.id) }] : null;
    case 'chat':
      return tap.id ? ['Chat', { agent: tap.id }] : null;
    case 'prompt':
    case 'proposal':
      return tap.id ? ['Item', { row: `turn:${tap.kind}:${tap.id}` }] : null;
    case 'device_ask':
      return tap.id ? ['Item', { row: `device_ask:${tap.id}` }] : null;
    default:
      return null;
  }
}

let waiting: NoticeTap | null = null;
let picking = false;

/** Opens the waiting tap once the screens of its cluster are up; another cluster is picked first. */
function openWaiting(): void {
  const tap = waiting;
  if (!tap || !nav.isReady()) return;
  const picked = clusters.state.list?.find((c) => c.picked);
  if (picked?.id !== tap.cluster) {
    const list = clusters.state.list;
    if (!list) return;
    if (!list.some((c) => c.id === tap.cluster) || picking) {
      if (!picking) waiting = null; // a cluster this phone left
      return;
    }
    picking = true;
    void clusters.pick(tap.cluster).finally(() => (picking = false)); // the new cluster's screens call again
    return;
  }
  waiting = null;
  const to = screenOf(tap);
  if (to) nav.navigate(...(to as [keyof Screens, never]));
}

/** Takes a pressed notice, whether it started the app or came while it ran; `ready` is called again when the screens are up. */
export function useNoticeTaps(): () => void {
  useEffect(() => {
    const take = (tap: NoticeTap | null) => {
      if (!tap) return;
      waiting = tap;
      openWaiting();
    };
    take(Link.openedNotice());
    const sub = Link.addListener('notice', () => take(Link.openedNotice()));
    return () => sub.remove();
  }, []);
  return openWaiting;
}

/** Asks iOS for notices when a request is opened, the first time a notice means something; iOS remembers the answer. */
export function useAskNotices(): void {
  useEffect(() => void Link.askNotices().catch(() => undefined), []);
}
