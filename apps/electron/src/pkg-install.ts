// What an update is going to and why, kept in one place: the only caller of the view's preparing, failed and idle for a release. A failure keeps what
// the install was for, so Try again and the failure's timer know what to do without a callback built at each call site, and a step that was
// begun in an earlier turn does nothing once the turn has moved.
import type { UpdateFlow } from '#src/update-flow.ts';

/** What an install goes to: the channel's newest, read again at each try; or exactly the version a master names. */
export type Want = { from: 'channel' } | { from: 'master'; version: string };

export type State = { at: 'none' } | { at: 'offered' | 'asking' | 'installing' | 'failed'; want: Want; version: string };

/** What a failure shows: the reason, and the release it is about when that is not what the view names. */
export interface Failure {
  reason: string;
  log?: string;
  version: string;
  page?: string;
}

export class Install {
  state: State = { at: 'none' };
  private turn = 0;
  /** Set while nobody asked for the install: it goes on only while this says it may (auto-update.ts). */
  private may: (() => boolean) | undefined;
  private flow: UpdateFlow;
  /** Runs `want` again inside the turn `begin` gave: a channel's read and install, or a master's version's. */
  private run: (want: Want, version: string, turn: number) => void;
  /** The failure's timer: what a failure of this want does by itself. */
  private later: (want: Want) => void;
  constructor(flow: UpdateFlow, run: Install['run'], later: Install['later']) {
    this.flow = flow;
    this.run = run;
    this.later = later;
  }

  /** Whether an install runs, or reads the release it will install. */
  busy(): boolean {
    return this.state.at === 'asking' || this.state.at === 'installing';
  }

  /** Begins an install, reading its release first; its turn, or null while one runs (it is left to end). */
  begin(want: Want, version: string, may?: () => boolean): number | null {
    if (this.busy()) return null;
    this.may = may;
    this.state = { at: 'asking', want, version };
    return ++this.turn;
  }

  /** A person asked for what runs now: it is theirs from here. */
  pressed(): void {
    this.may = undefined;
  }

  private held(): boolean {
    return !!this.may && !this.may();
  }

  /** At the restart: false when nobody asked and it may not now, and the install is put aside, to be offered or asked again. */
  restarts(turn: number): boolean {
    if (!this.mine(turn) || !this.held()) return true;
    this.turn++;
    this.state = { at: 'none' };
    this.flow.idle();
    return false;
  }

  /** The release was read: the download begins. */
  running(turn: number): void {
    if (this.mine(turn) && this.state.at === 'asking') this.state = { ...this.state, at: 'installing' };
  }

  /** Whether `turn` is still the one that counts. */
  mine(turn: number): boolean {
    return turn === this.turn;
  }

  /** A release is offered for `want`: whatever failed is put aside. */
  offered(want: Want, version: string): void {
    this.turn++;
    this.state = { at: 'offered', want, version };
  }

  say(turn: number, { step, fraction }: { step: string; fraction: number }, now: { version?: string; page?: string }): void {
    if (!this.mine(turn)) return;
    if (this.state.at === 'installing' && now.version) this.state = { ...this.state, version: now.version }; // the release found newer meanwhile
    this.flow.preparing(step, fraction, now);
  }

  /** The turn's own end with nothing to install. */
  none(turn: number): void {
    if (!this.mine(turn)) return;
    this.state = { at: 'none' };
    this.flow.idle();
  }

  fail(turn: number, f: Failure): void {
    if (!this.mine(turn) || !this.busy()) return;
    if (this.state.at === 'none') return;
    const { want } = this.state;
    this.state = { at: 'failed', want, version: f.version };
    this.flow.failed({
      reason: f.reason,
      log: f.log ?? '',
      version: f.version,
      page: f.page ?? '',
      retry: () => {
        this.pressed();
        this.retry();
      },
      again: () => this.again(),
    });
  }

  /** Try again, and a master's failure's timer: the view leaves the failure at once, while the release is read again. */
  private retry(): void {
    if (this.state.at !== 'failed') return;
    const { want, version } = this.state;
    this.state = { at: 'asking', want, version };
    const turn = ++this.turn;
    this.flow.preparing('Downloading', 0, { version });
    this.run(want, version, turn);
  }

  private again(): void {
    if (this.state.at !== 'failed') return;
    if (this.state.want.from !== 'master') this.later(this.state.want);
    else if (this.held()) this.drop();
    else this.retry();
  }

  /** A failure, or the read of a retry, is not wanted any more (the master asks for something else, or its first ask comes): the view returns to idle. */
  drop(): void {
    if (this.state.at !== 'failed' && this.state.at !== 'asking') return;
    this.turn++;
    this.state = { at: 'none' };
    this.flow.idle(); // stops the failure's timer
  }
}
