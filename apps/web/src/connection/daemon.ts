import type { KV } from '@handline/app-core/shared';
import { isTailscaleHost } from '@handline/client';

const LOOPBACK = new Set(['localhost', '127.0.0.1', '[::1]', '::1']);

/** The daemon's WebSocket: `?daemon=`, else `/rpc` on the page's own origin - the daemon that served a built page, or in development the
 * vite server's tunnel to the daemon (HANDLINE_LISTEN_WS). Plain ws is for loopback, the page's own origin, this machine's own address and
 * a Tailscale name, the plain doors the desktop shell joins too; any other daemon should be served over https, or its token travels in clear. */
export function daemonUrl(
  search: string,
  loc: { protocol: string; host: string },
  /** This machine's own address, from the desktop shell (shell:own-host): Tailscale encrypts it, so plain ws to it is not clear text. */
  ownHost: string | null = null,
): { url: string; insecure: boolean } {
  const ws = loc.protocol === 'https:' ? 'wss' : 'ws';
  const given = new URLSearchParams(search).get('daemon');
  if (given === null) return { url: `${ws}://${loc.host}/rpc`, insecure: false };
  let insecure = true;
  try {
    const u = new URL(given);
    const plainDoor = LOOPBACK.has(u.hostname) || u.hostname === ownHost || isTailscaleHost(u.hostname);
    insecure = u.protocol !== 'wss:' && u.host !== loc.host && !plainDoor;
  } catch {
    /* not a URL */
  }
  return { url: given, insecure };
}

export function browserStorage(): KV | null {
  try {
    return localStorage;
  } catch {
    return null;
  }
}

/** Whether the daemon this page talks to runs on this machine: a page it served itself on loopback, or a `?daemon=` on loopback or on
 *  this machine's own address (shell:own-host). */
export function daemonOnThisMachine(search: string, loc: { hostname: string }, ownHost: string | null): boolean {
  const here = (h: string) => LOOPBACK.has(h) || (!!ownHost && h === ownHost);
  const given = new URLSearchParams(search).get('daemon');
  if (given === null) return here(loc.hostname);
  try {
    return here(new URL(given).hostname);
  } catch {
    return false;
  }
}

/** Whether this page's own daemon runs on this Mac; fixed for the page's life. */
export const daemonHere = daemonOnThisMachine(location.search, location, browserStorage()?.getItem('shell:own-host') || null);
