// A Mac lent to a master runs the master's release, never its own channel's newest (docs/several-machines.md): its app installs the
// version the master names, and a person's Update here asks the master to update first, this Mac following it.
import type { UpdateLooked } from '@handline/app-core';
import type { UpdateFlow } from '#src/update-flow.ts';

/** What a master asks of this app through an engine (app-update.json, node.heartbeat's app_update): its release; when to install it
 * ('now' its row's Update, 'idle' Auto once no window is open, '' at an Update); and the version the master's own Update installs. */
export interface MasterAsk {
  version: string;
  install: '' | 'now' | 'idle';
  newer: string;
}

/** A MasterAsk from app-update.json's parsed text, null for anything else. */
export function masterAsk(v: unknown): MasterAsk | null {
  const o = v as { version?: unknown; install?: unknown; newer?: unknown } | null;
  if (typeof o?.version !== 'string' || !o.version) return null;
  const install = o.install === 'now' || o.install === 'idle' ? o.install : '';
  return { version: o.version, install, newer: typeof o.newer === 'string' ? o.newer : '' };
}

/** How long a person's Update here waits for the master to move before it is given up. */
export const PRESS_MS = 15 * 60_000;

export class Follow {
  private o: {
    current: string;
    flow: UpdateFlow;
    install: (version: string) => Promise<UpdateLooked>;
    /** devices.update_all at the master: it updates itself first while it has an update, else the machines behind it, this one too. */
    askMaster: () => Promise<void>;
    windowOpen: () => boolean;
    now?: () => number;
  };
  private ask: MasterAsk | null = null;
  /** The version a person's Update here asked for, installed as soon as the master runs it, and when it was asked. */
  private wanted = '';
  private pressedAt = 0;
  private pressing = false;
  /** The master's release being installed, until the app restarts on it or the install fails. */
  private installing = '';
  /** A release whose install failed: tried again by the failure's timer, not at each beat. */
  private failed = '';
  constructor(o: Follow['o']) {
    this.o = o;
    o.flow.onChange(() => {
      if (o.flow.view.phase !== 'failed')
        this.failed = ''; // tried again, or put aside: a beat may install it again
      else if (this.installing) {
        this.failed = this.installing; // failed after it began: the updater's timer tries it again
        this.installing = '';
      }
    });
  }

  /** Whether this app follows a master now: its own channel offers nothing then. */
  following(): boolean {
    return this.ask !== null;
  }

  /** Takes the master's newest ask, null for none (no master reached, or one that runs no release). */
  take(ask: MasterAsk | null): void {
    const was = this.ask;
    this.ask = ask;
    const { flow, current } = this.o;
    const behind = !!ask && ask.version !== current;
    if (this.wanted && (!ask || (!behind && ask.version === this.wanted) || this.clock() - this.pressedAt > PRESS_MS)) this.givePress();
    if (this.failed && this.failed !== ask?.version) this.dropFailure(); // its retry would install a release nobody asks for now
    if (!ask) {
      if (was && this.offering()) flow.idle(); // its own channel offers again
      return;
    }
    if (!was && flow.view.phase === 'failed' && !this.installing) flow.idle(); // its own channel's failure is not this one's
    const now = ask.install === 'now' || (ask.install === 'idle' && !this.o.windowOpen()) || ask.version === this.wanted;
    if (behind && now) return this.installMaster(ask.version);
    const newer = ask.newer !== current ? ask.newer : '';
    const offer = behind ? ask.version : newer;
    if (!offer) {
      if (this.offering()) flow.idle();
      return;
    }
    if (this.offering() && flow.view.version === offer) return;
    if (flow.view.phase === 'preparing' || flow.view.phase === 'failed') return;
    flow.ready({ version: offer, restart: () => void this.press() });
  }

  /** A person's Update here: the master updates first, and this Mac installs its version once it runs it. */
  async press(): Promise<UpdateLooked> {
    const ask = this.ask;
    if (!ask) return 'none';
    if (this.pressing || this.wanted) return 'installing';
    if (!ask.newer && ask.version === this.o.current) return 'none';
    this.pressing = true;
    this.wanted = ask.newer || ask.version;
    this.pressedAt = this.clock();
    this.o.flow.preparing('Updating the master', 0);
    try {
      await this.o.askMaster();
    } catch (e) {
      this.wanted = '';
      this.o.flow.failed({
        reason: e instanceof Error ? e.message : String(e),
        retry: () => void this.press(),
        again: () => this.o.flow.idle(),
      });
      return 'failed';
    } finally {
      this.pressing = false;
    }
    if (ask.version !== this.o.current && !ask.newer) this.installMaster(ask.version);
    return 'installing';
  }

  private installMaster(version: string): void {
    if (this.installing === version || this.failed === version) return;
    this.installing = version;
    void this.o.install(version).then((r) => {
      if (r === 'installing') return;
      this.installing = '';
      this.wanted = '';
      this.failed = version;
      const again = () => {
        this.failed = '';
        if (this.ask?.version === version) this.installMaster(version);
        else this.o.flow.idle();
      };
      this.o.flow.failed({ reason: `The release of ${version} could not be read.`, retry: again, again });
    });
  }

  /** The master did not move for a person's Update (nothing to update, a failure there, or gone): the Update can be pressed again. */
  private givePress(): void {
    this.wanted = '';
    if (this.o.flow.view.phase === 'preparing' && !this.installing) this.o.flow.idle();
  }

  private dropFailure(): void {
    this.failed = '';
    if (this.o.flow.view.phase === 'failed') this.o.flow.idle(); // stops its timer
  }

  private clock(): number {
    return (this.o.now ?? Date.now)();
  }

  private offering(): boolean {
    const p = this.o.flow.view.phase;
    return p === 'ready' || p === 'later';
  }
}
