// A Mac lent to a master runs the master's release, never its own channel's newest nor one newer than the master's
// (docs/several-machines.md): its app installs the version the master names when it runs an older one, never going back, by itself
// once its engine says no agent turn runs here, and at once at a person's Update here, which updates this Mac alone.
import fs from 'node:fs';
import path from 'node:path';
import type { UpdateLooked } from '@handline/app-core/shared';
import { isNewer, type VersionInstall } from '#src/pkg-update.ts';
import type { UpdateFlow } from '#src/update-flow.ts';

/** What a master asks of this app through an engine (app-update.json, node.heartbeat's app_update): its release, and when to install
 * it: 'now' its row's Update; 'idle' by itself once no window is open; 'due' by itself, windows open or not (this Mac is too old for
 * the master); '' at an Update here. The engine says '' for idle and due while an agent turn runs here. */
export interface MasterAsk {
  version: string;
  install: '' | 'now' | 'idle' | 'due';
}

const INSTALLS: readonly MasterAsk['install'][] = ['now', 'idle', 'due'];

/** A MasterAsk from app-update.json's parsed text, null for anything else. */
export function masterAsk(v: unknown): MasterAsk | null {
  const o = v as { version?: unknown; install?: unknown } | null;
  if (typeof o?.version !== 'string' || !o.version) return null;
  const install = INSTALLS.find((i) => i === o.install) ?? '';
  return { version: o.version, install };
}

/** The first runner with a usable update request, and the link to the master that asked. */
export function findMasterAsk<Link>(runners: readonly { home: string; link: Link }[]): { ask: MasterAsk; link: Link } | null {
  for (const { home, link } of runners) {
    try {
      const text = fs.readFileSync(path.join(home, 'app-update.json'), 'utf8');
      const ask = masterAsk(JSON.parse(text));
      if (ask) return { ask, link };
    } catch {
      /* none asked through this runner */
    }
  }
  return null;
}

export class Follow {
  private o: {
    current: string;
    flow: UpdateFlow;
    install: (version: string) => Promise<VersionInstall>;
    windowOpen: () => boolean;
    /** A version's release page, '' when this build has no repo. */
    page: (version: string) => string;
    /** The release whose install restarts this app, kept across the restart: its start says it was updated. */
    kept?: { read: () => string; write: (version: string) => void };
  };
  private ask: MasterAsk | null = null;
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
    if (this.failed && this.failed !== ask?.version) this.dropFailure(); // its retry would install a release nobody asks for now
    if (!ask) {
      if (was && this.offering()) flow.idle(); // its own channel offers again
      return;
    }
    if (!was && flow.view.phase === 'failed' && !this.installing) flow.idle(); // its own channel's failure is not this one's
    const behind = above(ask.version, current); // never back: a master behind this app goes up to it
    const now = ask.install === 'now' || ask.install === 'due' || (ask.install === 'idle' && !this.o.windowOpen());
    if (behind && now) {
      this.installMaster(ask.version);
      return;
    }
    if (!behind) {
      if (this.offering()) flow.idle();
      return;
    }
    if (was && this.offering() && flow.view.version === ask.version) return; // the first ask takes over a channel's offer of the same version
    if (flow.view.phase === 'preparing' || flow.view.phase === 'failed') return;
    const putOff = flow.view.phase === 'later' && flow.view.version === ask.version;
    flow.ready({ version: ask.version, page: this.o.page(ask.version), restart: () => void this.press() });
    if (putOff) flow.later();
  }

  /** A person's Update here: this Mac installs the master's release, never asking the master to update. */
  async press(): Promise<UpdateLooked> {
    const ask = this.ask;
    if (!ask || !above(ask.version, this.o.current)) return 'none';
    return this.installMaster(ask.version);
  }

  /** 'installing' while an install runs, this one or one begun before; 'failed' while this version's failure waits for its retry. */
  private installMaster(version: string): UpdateLooked {
    // One at a time: a version asked for while another installs goes in at a beat after that one failed, or the restart on it.
    const { phase } = this.o.flow.view;
    const busy = !!this.installing || phase === 'preparing'; // its own channel's, begun before the master asked
    if (this.failed === version) return 'failed';
    if (busy) return 'installing';
    this.installing = version;
    this.o.kept?.write(version);
    void this.o.install(version).then((r) => {
      if (r === 'installing') return;
      this.installing = '';
      this.failed = version;
      this.o.kept?.write('');
      const again = () => {
        this.failed = '';
        if (this.ask?.version === version) this.installMaster(version);
        else this.o.flow.idle();
      };
      this.o.flow.failed({
        reason: r === 'none' ? `it runs ${version} already` : r.error,
        retry: again,
        again,
        version,
        page: this.o.page(version),
      });
    });
    return 'installing';
  }

  private dropFailure(): void {
    this.failed = '';
    if (this.o.flow.view.phase === 'failed') this.o.flow.idle(); // stops its timer
  }

  private offering(): boolean {
    const p = this.o.flow.view.phase;
    return p === 'ready' || p === 'later';
  }
}

/** How long the restart's "Updated to" stays to be said to a page opening late; a reload after it says nothing. */
const SAID_MS = 60_000;

/** Whether v is a version newer than current; '' is none. */
const above = (v: string, current: string): boolean => !!v && isNewer(v, current);
