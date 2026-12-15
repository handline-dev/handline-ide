// The web tabs whose page the app window makes anew in another session, for an agent's ask or because the page went on there by itself.
import type { ShellWebTabNotice } from '@handline/app-core/shared';

export type Go = Extract<ShellWebTabNotice, { kind: 'webtab_go' }>;
/** How long a page that went on by itself may take to be made anew. */
export const MOVED_MS = 10_000;
/** `open`: the agent's ask the new page answers, '' for a page that went on by itself; `next`: the ask that came meanwhile. */
export type Remake = { open: string; next?: Go };

export class Remakes {
  private tabs = new Map<string, Remake>();

  has(tab: string): boolean {
    return this.tabs.has(tab);
  }

  /** The page is made anew for the agent's ask `open`. */
  ask(tab: string, open: string): void {
    this.tabs.set(tab, { open });
  }

  /** The page went on by itself; `late` is called with the ask that came meanwhile when no new page comes in time. */
  move(tab: string, late: (next?: Go) => void): void {
    const remake: Remake = { open: '' };
    this.tabs.set(tab, remake);
    setTimeout(() => this.tabs.get(tab) === remake && late(remake.next), MOVED_MS).unref?.();
  }

  /** Keeps the agent's ask for the new page while a page that went on by itself is made anew; false when none is. */
  wait(n: Go): boolean {
    const remake = this.tabs.get(n.tab);
    if (remake?.open !== '') return false;
    remake.next = n;
    return true;
  }

  /** The new page came, or nobody waits for it. */
  end(tab: string): Remake | undefined {
    const remake = this.tabs.get(tab);
    this.tabs.delete(tab);
    return remake;
  }

  clear(): void {
    this.tabs.clear();
  }
}
