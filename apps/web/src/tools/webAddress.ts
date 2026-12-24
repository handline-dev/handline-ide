// What the Web tab's address bar makes of what was typed, and the words for a page that did not load.
import type { Failed } from '#src/tools/webTitles.ts';
import type { Machine } from '#src/tools/webMachine.ts';

const SEARCH = 'https://www.google.com/search?q=';
const LOCAL_ENDS = ['.localhost', '.local', '.test', '.internal', '.lan', '.home.arpa'];

/** A host on this machine or the local network, which serves plain http: localhost, an IP, a local-only name. */
export function isLocalHost(host: string): boolean {
  const h = host.toLowerCase();
  return h === 'localhost' || h.startsWith('[') || /^\d{1,3}(\.\d{1,3}){3}$/.test(h) || LOCAL_ENDS.some((e) => h.endsWith(e));
}

/** Where Enter in the address bar goes: an address (`localhost:5173`, `example.com/a`, a full URL) as typed, anything else a search.
 * Without a scheme, a local host or one with a port gets http (a dev server), any other https, as a browser's address bar does. */
export function addressOf(typed: string): string | null {
  const t = typed.trim();
  if (!t) return null;
  if (/^https?:\/\//i.test(t)) return t;
  if (!/\s/.test(t)) {
    try {
      const u = new URL(`http://${t}`);
      if (u.hostname === 'localhost' || u.hostname.includes('.') || u.hostname.startsWith('['))
        return `${isLocalHost(u.hostname) || u.port ? 'http' : 'https'}://${t}`;
    } catch {
      /* not an address */
    }
  }
  return SEARCH + encodeURIComponent(t);
}

export const parsed = (url: string) => {
  try {
    return new URL(url);
  } catch {
    return null;
  }
};

/** Chromium's error codes (net_error_list.h) that the words below tell apart. */
const NET = {
  socks: -120,
  proxy: -130,
  refused: -102,
  closed: -100,
  reset: -101,
  noName: -105,
  offline: -106,
  timedOut: -7,
  slow: -118,
  empty: -324,
  notTls: -107,
  unsafePort: -312,
};
/** Chromium's certificate errors are -200 to -299. */
const certificate = (code: number) => code <= -200 && code > -300;

/** Why a page on another machine did not load: Chromium names any failure of its proxy the same, so the app's state tells them apart. */
function machineWhy(m: Machine): string {
  if (m.unreachable) return `Can't reach the main computer, ${m.master}`;
  if (m.offline) return `${m.name} is offline`;
  return `Nothing answers on ${m.name} · server down?`;
}

/** What the tab says of a load that failed: a heading naming the host, and one line on why and what to do. `machine`: the page came
 * from another machine, through its cluster's master. */
export function failWords(f: Failed, machine?: Machine | null): { title: string; why: string } {
  const u = parsed(f.url);
  const host = u?.host ?? f.url;
  const local = !!u && isLocalHost(u.hostname);
  const title = `Can't reach ${host}`;
  if (machine && (f.code === NET.socks || f.code === NET.proxy)) return { title, why: machineWhy(machine) };
  if (f.code === NET.refused) return { title, why: local ? 'Nothing answers · server down?' : 'Connection refused' };
  if (f.code === NET.noName) return { title, why: 'No such site · typo?' };
  if (f.code === NET.offline) return { title, why: 'This device is offline' };
  if (f.code === NET.timedOut || f.code === NET.slow) return { title, why: 'Took too long' };
  if (f.code === NET.empty || f.code === NET.closed || f.code === NET.reset) return { title, why: 'Closed without an answer' };
  if (f.code === NET.unsafePort) return { title, why: 'The browser blocks this port' };
  if (f.code === NET.notTls) return { title, why: 'Not over https' };
  if (certificate(f.code)) return { title, why: 'Certificate not trusted' };
  return { title, why: 'Did not load' };
}

/** The same address over http, offered where an https one did not load: a site on a private network may serve http only. */
export const overHttp = (url: string) => (/^https:\/\//i.test(url) ? `http://${url.slice(8)}` : null);
