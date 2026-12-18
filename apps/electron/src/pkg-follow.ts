// A Mac lent to a master runs the master's release, never its own channel's newest (docs/several-machines.md): its app installs the
// version the master names when it runs an older one, never going back, and a person's Update here asks the master to update first,
// this Mac following it; while a cluster update is under way the update shows here until this app runs its version.
import type { UpdateLooked } from '@handline/app-core/shared';
import { isNewer } from '#src/pkg-update.ts';
import type { UpdateFlow } from '#src/update-flow.ts';

/** What a master asks of this app through an engine (app-update.json, node.heartbeat's app_update): its release; when to install it
 * ('now' its row's Update or a cluster update, 'idle' Auto once no window is open, '' at an Update); the version the master's own
 * Update installs; and the version a cluster update under way takes every machine to ('' for none). */
export interface MasterAsk {
  version: string;
  install: '' | 'now' | 'idle';
  newer: string;
  updating: string;
}

/** A MasterAsk from app-update.json's parsed text, null for anything else. */
export function masterAsk(v: unknown): MasterAsk | null {
  const o = v as { version?: unknown; install?: unknown; newer?: unknown; updating?: unknown } | null;
  if (typeof o?.version !== 'string' || !o.version) return null;
  const install = o.install === 'now' || o.install === 'idle' ? o.install : '';
  const str = (x: unknown) => (typeof x === 'string' ? x : '');
  return { version: o.version, install, newer: str(o.newer), updating: str(o.updating) };
}

/** How long a cluster update shows here, from its press or first word, before it is given up. */
export const PRESS_MS = 15 * 60_000;

export class Follow {
  private o: {
    current: string;
    flow: UpdateFlow;
    install: (version: string) => Promise<UpdateLooked>;
    /** devices.update_all at the master: it updates itself first while it has an update, else the machines behind it, this one too. */
    askMaster: () => Promise<void>;
    windowOpen: () => boolean;
    /** A version's release page, '' when this build has no repo. */
    page: (version: string) => string;
    now?: () => number;
    /** The release whose install restarts this app, kept across the restart: its start says it was updated. */
    kept?: { read: () => string; write: (version: string) => void };
  };
  private ask: MasterAsk | null = null;
  /** The version a cluster update takes this Mac to while one is under way here (pressed here, or the master's word), and since when:
   * the update shows until this app runs it, the master ends it, or it is given up. */
  private goal = '';
  private goalAt = 0;
  /** The master has said the goal's update is under way, so its word that none is ends it here; before that its word is from before the press. */
  private told = false;
  /** A cluster update given up here by the clock: the master's word of it is not taken again. */
  private dropped = '';
  private pressing = false;
  /** The master's release being installed, until the app restarts on it or the install fails. */
  private installing = '';
  /** A release whose install failed: tried again by the failure's timer, not at each beat. */
  private failed = '';
  constructor(o: Follow['o']) {
    this.o = o;
    if (o.kept?.read() === o.current) {
      o.kept.write('');
      o.flow.updated(o.current);
      setTimeout(() => o.flow.updated(''), SAID_MS).unref?.();
    }
    o.flow.onChange(() => {
      if (o.flow.view.phase !== 'failed') {
        const { phase, version } = o.flow.view;
        if (phase === 'preparing' && version === this.failed) this.installing = version; // the updater's timer or Try again
        this.failed = ''; // put aside: a beat may install it again
      } else if (this.installing) {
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
    this.trackGoal(ask);
    if (this.failed && this.failed !== ask?.version) this.dropFailure(); // its retry would install a release nobody asks for now
    if (!ask) {
      if (this.goal) return this.showGoal(); // the master is starting again on it
      if (was && this.offering()) flow.idle(); // its own channel offers again
      return;
    }
    if (!was && flow.view.phase === 'failed' && !this.installing) flow.idle(); // its own channel's failure is not this one's
    const behind = above(ask.version, current); // never back: a master behind this app goes up to it
    const now = ask.install === 'now' || (ask.install === 'idle' && !this.o.windowOpen()) || (!!this.goal && ask.version === this.goal);
    if (behind && now) return this.installMaster(ask.version);
    if (this.goal) return this.showGoal();
    const offer = above(ask.newer, current) ? ask.newer : behind ? ask.version : ''; // what press() goes to
    if (!offer) {
      if (this.offering()) flow.idle();
      return;
    }
    if (was && this.offering() && flow.view.version === offer) return; // the first ask takes over a channel's offer of the same version
    if (flow.view.phase === 'preparing' || flow.view.phase === 'failed') return;
    const putOff = flow.view.phase === 'later' && flow.view.version === offer;
    flow.ready({ version: offer, page: this.o.page(offer), restart: () => void this.press() });
    if (putOff) flow.later();
  }

  /** A person's Update here: the master updates first, and this Mac installs its version once it runs it. */
  async press(): Promise<UpdateLooked> {
    const ask = this.ask;
    if (!ask) return 'none';
    if (this.pressing || this.goal) return 'installing';
    const current = this.o.current;
    if (!above(ask.newer, current) && !above(ask.version, current)) return 'none';
    this.pressing = true;
    const version = above(ask.newer, current) ? ask.newer : ask.version;
    this.setGoal(version, { told: false });
    this.showGoal();
    try {
      await this.o.askMaster();
    } catch (e) {
      this.goal = '';
      this.o.flow.failed({
        reason: e instanceof Error ? e.message : String(e),
        retry: () => void this.press(),
        again: () => this.o.flow.idle(),
        version,
        page: this.o.page(version),
      });
      return 'failed';
    } finally {
      this.pressing = false;
    }
    const now = this.ask;
    if (now && this.goal === now.version && above(now.version, current)) this.installMaster(now.version);
    return 'installing';
  }

  /** Starts, keeps or ends the goal by the master's word and the clock. */
  private trackGoal(ask: MasterAsk | null): void {
    const current = this.o.current;
    if (ask?.updating) {
      if (!above(ask.updating, current)) return this.endGoal(); // this Mac runs it: what is left is the others'
      if (ask.updating === this.dropped) return;
      if (ask.updating !== this.goal) this.setGoal(ask.updating, { told: true });
      this.told = true;
    } else if (ask && this.told) return this.endGoal(); // every machine got there, or the master gave up
    if (this.goal && this.clock() - this.goalAt > PRESS_MS) {
      this.dropped = this.goal;
      const gone = this.o.flow.view.phase === 'preparing' && !this.installing;
      this.endGoal();
      if (gone)
        this.o.flow.failed({
          reason: "Main computer's update did not finish",
          retry: () => void this.press(),
          again: () => this.o.flow.idle(),
          version: this.dropped,
          page: this.o.page(this.dropped),
        });
    }
  }

  private setGoal(version: string, { told }: { told: boolean }): void {
    this.goal = version;
    this.goalAt = this.clock();
    this.told = told;
  }

  private endGoal(): void {
    if (!this.goal) return;
    this.goal = '';
    this.told = false;
    if (this.o.flow.view.phase === 'preparing' && !this.installing) this.o.flow.idle();
  }

  /** While the master gets there first, the update shows as under way here. */
  private showGoal(): void {
    const { flow } = this.o;
    const { phase, step, version } = flow.view;
    const shown = phase === 'preparing' && step === MASTER_STEP && version === this.goal;
    if (this.installing || phase === 'failed' || shown) return;
    flow.preparing(MASTER_STEP, 0, { version: this.goal, page: this.o.page(this.goal) });
    flow.chained('master');
  }

  private installMaster(version: string): void {
    // One at a time: a version asked for while another installs goes in at a beat after that one failed, or the restart on it.
    const { phase, step } = this.o.flow.view;
    const busy = !!this.installing || (phase === 'preparing' && step !== MASTER_STEP); // its own channel's, begun before the master asked
    if (busy || this.failed === version) return;
    this.installing = version;
    this.o.kept?.write(version);
    if (this.goal) this.o.flow.chained('mac');
    void this.o.install(version).then((r) => {
      if (r === 'installing') return;
      this.installing = '';
      this.goal = '';
      this.told = false;
      this.failed = version;
      this.o.kept?.write('');
      const again = () => {
        this.failed = '';
        if (this.ask?.version === version) this.installMaster(version);
        else this.o.flow.idle();
      };
      this.o.flow.failed({ reason: `Release ${version} unreadable`, retry: again, again, version, page: this.o.page(version) });
    });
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

/** How long the restart's "Updated to" stays to be said to a page opening late; a reload after it says nothing. */
const SAID_MS = 60_000;

const MASTER_STEP = 'Updating the main computer';

/** Whether v is a version newer than current; '' is none. */
const above = (v: string, current: string): boolean => !!v && isNewer(v, current);
