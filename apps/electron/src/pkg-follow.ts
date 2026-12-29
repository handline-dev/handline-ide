// A Mac lent to a master runs the master's release, never its own channel's newest nor one newer than the master's
// (docs/several-machines.md): its app installs an older one up to the master's, by itself once no agent turn runs here and the app
// allows it (auto-update.ts), and at once at a person's Update here, which updates this Mac alone.
import fs from 'node:fs';
import path from 'node:path';
import type { UpdateLooked } from '@handline/app-core/shared';
import type { State } from '#src/pkg-install.ts';
import { isNewer, type VersionInstall } from '#src/pkg-update.ts';
import type { UpdateFlow } from '#src/update-flow.ts';

/** What a master asks of this app through an engine (app-update.json, node.heartbeat's app_update): its release, and when to install
 * it: 'now' its row's Update; 'idle' by itself once the app allows it; '' at an Update here. The engine says '' for idle while an
 * agent turn runs here. */
export interface MasterAsk {
  version: string;
  install: '' | 'now' | 'idle';
}

const INSTALLS: readonly MasterAsk['install'][] = ['now', 'idle'];

/** A MasterAsk from app-update.json's parsed text, null for anything else. */
export function masterAsk(v: unknown): MasterAsk | null {
  const o = v as { version?: unknown; install?: unknown } | null;
  if (typeof o?.version !== 'string' || !o.version) return null;
  // A master may say 'due' (a Mac too old for it) to install over open windows: here it waits as 'idle' does.
  const install = o.install === 'due' ? 'idle' : (INSTALLS.find((i) => i === o.install) ?? '');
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
    /** Installs exactly one release; what comes of it is the install's own, shown by the view (pkg-install.ts). */
    install: (version: string, may?: () => boolean) => Promise<VersionInstall>;
    /** What is being installed, and putting a failure aside. */
    installing: { state: () => State; drop: () => void; pressed: () => void };
    /** Whether an update may start by itself now (auto-update.ts). */
    mayInstall: () => boolean;
    /** A version's release page, '' when this build has no repo. */
    page: (version: string) => string;
    /** The release whose install restarts this app, kept across the restart: its start says it was updated. */
    kept?: { read: () => string; write: (version: string) => void };
  };
  private ask: MasterAsk | null = null;
  /** The release whose install the restart's note is kept for. */
  private keptFor = '';
  constructor(o: Follow['o']) {
    this.o = o;
    if (o.kept?.read() === o.current) {
      o.kept.write('');
      o.flow.updated(o.current);
      setTimeout(() => o.flow.updated(''), SAID_MS).unref?.();
    }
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
    const state = this.o.installing.state();
    // A failure whose retry would install a release nobody asks for now, or the first ask finding its own channel's failure: put aside.
    if (state.at === 'failed' && state.want.from === 'master' && state.version !== ask?.version) this.o.installing.drop();
    const channelsOwn = (state.at === 'failed' || state.at === 'asking') && state.want.from === 'channel';
    if (channelsOwn && !!ask && !was) this.o.installing.drop();
    const keepsIt = (state.at === 'installing' || state.at === 'asking' || state.at === 'failed') && state.version === this.keptFor; // a failure's retry restarts on it
    if (this.keptFor && !keepsIt) this.keep('');
    if (!ask) {
      if (was && this.offering()) flow.idle(); // its own channel offers again
      return;
    }
    const behind = above(ask.version, current); // never back: a master behind this app goes up to it
    const now = ask.install === 'now' || (ask.install === 'idle' && this.o.mayInstall());
    if (behind && now) {
      this.installMaster(ask.version, ask.install === 'idle' ? this.o.mayInstall : undefined);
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
  private installMaster(version: string, may?: () => boolean): UpdateLooked {
    // One at a time: a version asked for while another installs goes in at a beat after that one failed, or the restart on it.
    const state = this.o.installing.state();
    if (state.at === 'failed' && state.want.from === 'master' && state.version === version) return 'failed';
    if (state.at === 'installing' || state.at === 'asking' || this.o.flow.view.phase === 'preparing') {
      if (!may) this.o.installing.pressed();
      return 'installing';
    }
    this.keep(version);
    void this.o.install(version, may);
    return 'installing';
  }

  private keep(version: string): void {
    this.keptFor = version;
    this.o.kept?.write(version);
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
