// One debugger per web tab's page, shared by the element pick and the agent's endpoint (web-endpoint.ts): the first lease attaches,
// the last one given back detaches. A detach nobody asked for (the person opened the page's developer tools) ends every lease at
// once, and a lease from before it gives back nothing of a later attach.

/** The part of a page (Electron's WebContents) a lease touches. */
export interface Leased {
  isDestroyed(): boolean;
  debugger: {
    isAttached(): boolean;
    attach(version?: string): void;
    detach(): void;
    on(event: 'detach', listener: () => void): unknown;
    removeListener(event: 'detach', listener: () => void): unknown;
  };
}

/** One holder's lease: given back once; held while its attach lasts. */
export interface Lease {
  held(): boolean;
  give(): void;
}

type Attach = { count: number; onDetach: () => void };

export class DebugLeases {
  private held = new Map<Leased, Attach>();

  /** Takes a lease on the page's debugger, attaching it if no lease holds it; throws when another debugger has the page. */
  take(page: Leased): Lease {
    let a = this.held.get(page);
    if (!a || !page.debugger.isAttached()) {
      this.forget(page);
      page.debugger.attach('1.3');
      const onDetach = () => this.forget(page);
      page.debugger.on('detach', onDetach);
      a = { count: 0, onDetach };
      this.held.set(page, a);
    }
    a.count++;
    const mine = a;
    let given = false;
    return {
      held: () => !given && this.held.get(page) === mine,
      give: () => {
        if (given) return;
        given = true;
        if (this.held.get(page) !== mine || --mine.count > 0) return;
        this.forget(page);
        try {
          if (!page.isDestroyed() && page.debugger.isAttached()) page.debugger.detach();
        } catch {
          /* already let go */
        }
      },
    };
  }

  /** How many leases the page's attach has. */
  count(page: Leased): number {
    return this.held.get(page)?.count ?? 0;
  }

  private forget(page: Leased): void {
    const a = this.held.get(page);
    if (!a) return;
    this.held.delete(page);
    try {
      page.debugger.removeListener('detach', a.onDetach);
    } catch {
      /* gone */
    }
  }
}

/** The app's one set of leases. */
export const leases = new DebugLeases();
