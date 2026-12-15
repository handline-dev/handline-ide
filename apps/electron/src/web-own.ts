// A web tab whose machine is another reaches none of this Mac's own addresses: a request for one, from its page or a popup of it, is
// refused before it is sent, or its page moves to the machine's session, where the address is that machine's. The window says each
// page's machine (webTab); a request sent before that word waits for it.
import { isLoopbackUrl } from '@handline/client';

/** The part of Electron's request this reads. A worker's request names no page. */
export interface PageRequest {
  url: string;
  method: string;
  resourceType: string;
  webContentsId?: number;
}
type Answer = (r: { cancel?: boolean }) => void;
export interface OwnGuardDeps {
  /** The page goes on to `url` in its machine's session: made anew there. */
  move(id: number, url: string): void;
}

/** How long a page's request for an own address waits for the window to say the page's machine. */
export const TOLD_MS = 5000;
/** The refused requests kept of a page, the newest. */
const LINES = 50;

/** The wildcard addresses, which reach this Mac itself and which Chromium never sends to a proxy, each with the loopback one that
 * reaches the same server. */
const WILDCARD = new Map([
  ['0.0.0.0', '127.0.0.1'],
  ['[::ffff:0:0]', '127.0.0.1'],
  ['[::]', '[::1]'],
]);

/** The address to use in place of one no machine's session carries, or null when one does. */
export function carried(url: string): string | null {
  const u = URL.parse(url);
  const host = u && WILDCARD.get(u.hostname);
  if (!host) return null;
  u.hostname = host;
  return u.href;
}

/** A request's address in an agent's console: its query may hold a sign-in's code. */
const named = (url: string) => {
  const u = new URL(url);
  return `${u.protocol}//${u.host}${u.pathname}`;
};

export class OwnGuard {
  /** Whether each page's machine is another than this Mac. Kept for the app's life, as a popup may outlive the page that opened it. */
  private away = new Map<number, boolean>();
  private openers = new Map<number, number>();
  private waiting = new Set<() => boolean>();
  private lines = new Map<number, string[]>();
  private d: OwnGuardDeps;
  private toldMs: number;
  constructor(d: OwnGuardDeps, toldMs = TOLD_MS) {
    this.d = d;
    this.toldMs = toldMs;
  }

  /** The window says whether the page's machine is another. */
  told(id: number, { away }: { away: boolean }): void {
    this.away.set(id, away);
    this.retry();
  }

  /** A popup is its opener's tab's. */
  popup(opener: number, id: number): void {
    this.openers.set(id, opener);
    this.retry();
  }

  /** The page is gone: nobody reads what it was refused. */
  gone(id: number): void {
    this.lines.delete(id);
  }

  /** What the page now shown, and its popups, were refused, oldest first. */
  refused(id: number): string[] {
    return this.lines.get(id) ?? [];
  }

  /** Answers a request of this Mac's own session. */
  own(r: PageRequest, answer: Answer): void {
    this.starts(r);
    const id = r.webContentsId;
    if (id === undefined || !isLoopbackUrl(r.url)) return answer({});
    const settle = () => {
      const away = this.away.get(this.tabPage(id));
      if (away === undefined) return false;
      answer(away ? this.refuse(id, r) : {});
      return true;
    };
    if (settle()) return;
    const timer = setTimeout(() => {
      this.waiting.delete(later);
      this.keep(id, `Refused ${named(r.url)}: the app did not say in time which machine this page's localhost is on`); // copy-ok: read by the agent
      answer({ cancel: true });
    }, this.toldMs);
    const later = () => {
      if (!settle()) return false;
      clearTimeout(timer);
      return true;
    };
    this.waiting.add(later);
  }

  /** Answers a request of a machine's session: its proxy takes every own address but the wildcard ones. */
  machine(r: PageRequest, answer: Answer): void {
    this.starts(r);
    const use = carried(r.url);
    if (!use) return answer({});
    if (r.webContentsId !== undefined) this.note(r.webContentsId, r.url, use);
    answer({ cancel: true });
  }

  private refuse(id: number, r: PageRequest): { cancel: true } {
    const use = carried(r.url);
    if (!use && r.resourceType === 'mainFrame' && r.method === 'GET' && !this.openers.has(id)) this.d.move(id, r.url);
    else this.note(id, r.url, use);
    return { cancel: true };
  }

  private note(id: number, url: string, use: string | null): void {
    const why = use
      ? `it does not reach the machine you run on, ${named(use)} does` // copy-ok: read by the agent
      : `localhost in this page is not the machine you run on, hl browser open ${named(url)} opens it from there`; // copy-ok: read by the agent
    this.keep(id, `Refused ${named(url)}: ${why}`); // copy-ok: read by the agent
  }

  private keep(id: number, line: string): void {
    const at = this.tabPage(id);
    this.lines.set(at, [...this.refused(at), line].slice(-LINES));
  }

  /** A page going elsewhere leaves behind what the one before it was refused. */
  private starts(r: PageRequest): void {
    if (r.resourceType === 'mainFrame' && r.webContentsId !== undefined) this.lines.delete(r.webContentsId);
  }

  private tabPage(id: number): number {
    let at = id;
    for (let up = this.openers.get(at); up !== undefined; up = this.openers.get(at)) at = up;
    return at;
  }

  private retry(): void {
    for (const later of this.waiting) if (later()) this.waiting.delete(later);
  }
}
