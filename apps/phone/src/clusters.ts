// The clusters this phone joined, as Go keeps them, and the calls that change them.
import type { NativeLink } from '#src/native.ts';

export interface Cluster {
  id: string;
  /** '' until its master first answered. */
  name: string;
  picked: boolean;
}

export interface ClustersState {
  /** null until the first read; stays null while the Keychain cannot be read. */
  list: Cluster[] | null;
  unreadable: boolean;
  /** The last cluster whose computer removed this phone, until dismissed or another is joined. */
  removed: { name: string } | null;
}

/** What Go said of a failed call, without the native module's own words around it. */
export const saidBy = (e: unknown): string => {
  const text = e instanceof Error ? e.message : String(e);
  return text.split('Caused by: ').at(-1)!.trim();
};

interface Told {
  /** Another cluster is about to be shown. */
  switching?: () => void;
  /** This phone left the cluster. */
  left?: (id: string) => void;
}

export class Clusters {
  state: ClustersState = { list: null, unreadable: false, removed: null };
  private listeners = new Set<() => void>();
  private reads = 0;
  private readonly link: NativeLink;

  private readonly told: Told;

  constructor(link: NativeLink, told: Told = {}) {
    this.link = link;
    this.told = told;
    link.addListener('removed', ({ name }) => {
      this.set({ removed: { name } });
      void this.read();
    });
  }

  subscribe = (fn: () => void): (() => void) => {
    this.listeners.add(fn);
    return () => void this.listeners.delete(fn);
  };
  snapshot = (): ClustersState => this.state;

  private set(part: Partial<ClustersState>): void {
    this.state = { ...this.state, ...part };
    for (const fn of this.listeners) fn();
  }

  /** Reads the list again; the newest read wins. */
  async read(): Promise<void> {
    const n = ++this.reads;
    try {
      const list = JSON.parse(await this.link.clusters()) as Cluster[];
      if (n === this.reads) this.set({ list, unreadable: false });
    } catch {
      if (n === this.reads) this.set({ unreadable: true });
    }
  }

  async join(link: string): Promise<void> {
    this.told.switching?.();
    await this.link.join(link.trim());
    this.set({ removed: null });
    this.askNotices();
    await this.read();
  }

  /** Asks iOS for leave to show notices once a cluster is joined: a calm moment, never over a request's buttons. iOS remembers the answer. */
  private askNotices(): void {
    void this.link.askNotices().catch(() => undefined);
  }

  /** An invite link's sign-in, in the system's sign-in sheet with a provider: the account's email, which the name is filled from.
   * Without a provider, the email of a sign-in kept for the link from an earlier try, '' for none. */
  inviteSignIn(link: string, provider?: 'google' | 'github'): Promise<string> {
    return this.link.inviteSignIn(link.trim(), provider ?? '');
  }

  /** Joins the cluster of an invite link signed in with, as `name`, and shows it. */
  async inviteJoin(link: string, name: string): Promise<void> {
    this.told.switching?.();
    await this.link.inviteJoin(link.trim(), name.trim());
    this.set({ removed: null });
    this.askNotices();
    await this.read();
  }

  /** Drops the sign-in kept for an invite link. */
  inviteDecline(link: string): Promise<void> {
    return this.link.inviteDecline(link.trim());
  }

  async pick(id: string): Promise<void> {
    this.told.switching?.();
    await this.link.pick(id);
    await this.read();
  }

  /** False when the cluster's master was not reached and still lists this phone. */
  async leave(id: string): Promise<boolean> {
    try {
      const reached = await this.link.leave(id);
      this.told.left?.(id);
      return reached;
    } finally {
      await this.read();
    }
  }

  dismissRemoved(): void {
    this.set({ removed: null });
  }
}
