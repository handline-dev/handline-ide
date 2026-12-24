// The size each web tab's page is laid out at: the pane's own, or a device's, by DevTools' device metrics override on the page's debugger.
// The person's pick in the tab's menu and an agent's hl browser viewport are one value. The override lasts while the debugger is attached,
// so a set size holds a lease (debug-lease.ts); the person's developer tools end every lease, and the size is set again when they close.
import { leases as appLeases, type DebugLeases, type Lease, type Leased } from '#src/debug-lease.ts';

export type Size = { width: number; height: number };
/** A device's view of a page: its size and whether it is a touch device, which lays the page out as a phone does. */
export type View = Size & { touch: boolean };
/** How a view came on a tab: a device holds the page (the size the tab had comes back when it lets go, and the person's pick meanwhile is kept for then),
 *  or the page was opened at it (the person's pick replaces it). */
export type ViewBy = 'hold' | 'open';

/** The part of a page (Electron's WebContents) a size uses. */
export interface SizedPage extends Leased {
  debugger: Leased['debugger'] & { sendCommand(method: string, params?: object): Promise<unknown> };
  on(event: 'devtools-closed', listener: () => void): unknown;
  removeListener(event: 'devtools-closed', listener: () => void): unknown;
}

const MAX = 10_000;

/** A size from the window or an agent: whole pixels from 1 to 10000, null for the pane's own; undefined when it is neither. */
export function sizeOf(v: unknown): Size | null | undefined {
  if (v === null) return null;
  const s: { width?: unknown; height?: unknown } | undefined = typeof v === 'object' ? v : undefined;
  const ok = (n: unknown): n is number => typeof n === 'number' && Number.isInteger(n) && n > 0 && n <= MAX;
  return s && ok(s.width) && ok(s.height) ? { width: s.width, height: s.height } : undefined;
}

/** The override for a size in a pane: the size, cut to the pane where it is larger (a scaled page would draw cut off). */
export function metrics(size: Size, pane: Size | null, mobile = false) {
  const width = pane ? Math.min(size.width, pane.width) : size.width;
  const height = pane ? Math.min(size.height, pane.height) : size.height;
  return { width, height, deviceScaleFactor: 0, mobile };
}

type Tab = {
  size: Size | null;
  view: { view: View; by: ViewBy } | null;
  pane: Size | null;
  page: SizedPage | null;
  lease: Lease | null;
  sent: string;
  touching: boolean;
  off: () => void;
};

export class TabSizes {
  private tabs = new Map<string, Tab>();
  private leases: DebugLeases;
  constructor(d: { leases?: DebugLeases } = {}) {
    this.leases = d.leases ?? appLeases;
  }

  size(tab: string): Size | null {
    return this.tabs.get(tab)?.size ?? null;
  }

  /** The tab showing the page, or null. */
  tabOf(page: SizedPage): string | null {
    for (const [tab, t] of this.tabs) if (t.page === page) return tab;
    return null;
  }

  /** The tab's size, or the pane it is drawn in, changed. */
  set(tab: string, change: { size?: Size | null; pane?: Size | null }): Promise<void> {
    const t = this.tab(tab);
    if (change.size !== undefined) {
      t.size = change.size;
      if (t.view?.by === 'open') t.view = null; // the person's pick replaces the size a page was opened at
    }
    if (change.pane !== undefined) t.pane = change.pane;
    return this.apply(t);
  }

  /** A device's view lays the tab out as that device does: held by it (`hold`, the size the tab had comes back with `release`) or the page
   *  opened at it (`open`, kept until the person picks a size or a device holds and lets go). */
  view(tab: string, view: View, by: ViewBy): Promise<void> {
    const t = this.tab(tab);
    t.view = { view, by };
    return this.apply(t);
  }

  /** The device let go of the tab: it is laid out at the size it had before. */
  release(tab: string): Promise<void> {
    const t = this.tabs.get(tab);
    if (!t) return Promise.resolve();
    t.view = null;
    return this.apply(t);
  }

  /** The page that shows the tab now, or null once it is gone: the old one is let go of, the new one sized. */
  show(tab: string, page: SizedPage | null): Promise<void> {
    const t = this.tab(tab);
    if (t.page === page) return this.apply(t);
    this.letGo(t);
    t.page = page;
    if (page) {
      const again = () => void this.apply(t);
      page.on('devtools-closed', again);
      t.off = () => void (!page.isDestroyed() && page.removeListener('devtools-closed', again));
    }
    if (!page && !t.size && !t.view) this.tabs.delete(tab);
    return this.apply(t);
  }

  private tab(tab: string): Tab {
    let t = this.tabs.get(tab);
    if (!t)
      this.tabs.set(
        tab,
        (t = { size: null, view: null, pane: null, page: null, lease: null, sent: '', touching: false, off: () => undefined }),
      );
    return t;
  }

  private async apply(t: Tab): Promise<void> {
    const page = t.page;
    if (!page || page.isDestroyed()) return;
    const size = t.view?.view ?? t.size;
    if (!size) {
      if (!t.lease) return;
      const lease = t.lease;
      t.lease = null;
      t.sent = '';
      const touching = t.touching;
      t.touching = false;
      // the last lease's detach ends the override; with an agent's lease still on, it is cleared
      if (lease.held() && this.leases.count(page) > 1) {
        await page.debugger.sendCommand('Emulation.clearDeviceMetricsOverride').catch(() => undefined);
        if (touching) await page.debugger.sendCommand('Emulation.setTouchEmulationEnabled', { enabled: false }).catch(() => undefined);
      }
      lease.give();
      return;
    }
    if (!t.lease?.held()) {
      t.sent = '';
      try {
        t.lease = this.leases.take(page);
      } catch {
        t.lease = null; // the developer tools are open: set when they close
        return;
      }
    }
    const touch = t.view?.view.touch ?? false;
    const m = metrics(size, t.pane, t.view !== null);
    const key = JSON.stringify({ ...m, touch });
    if (key === t.sent) return;
    t.sent = key;
    const send = (method: string, params?: object) => page.debugger.sendCommand(method, params);
    try {
      await send('Emulation.setDeviceMetricsOverride', m);
      if (touch !== t.touching) {
        await send('Emulation.setTouchEmulationEnabled', { enabled: touch });
        t.touching = touch;
      }
    } catch {
      t.sent = '';
    }
  }

  private letGo(t: Tab): void {
    t.off();
    t.off = () => undefined;
    t.lease?.give();
    t.lease = null;
    t.sent = '';
    t.touching = false;
  }
}
