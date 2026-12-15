// What the person is told about an update, in one place: preparing, ready, later, failed. The Updater (a build that changed under a running app) and the
// Follower (GitHub's main moved) both report here; the page draws it as one notice, the menu-bar menu says the same words.

export type UpdatePhase = 'idle' | 'preparing' | 'ready' | 'later' | 'failed';
export interface UpdateView {
  phase: UpdatePhase;
  /** While preparing: "Building (2 of 3)"; empty otherwise. */
  step: string;
  /** While preparing: how far along, 0 to 1. */
  fraction: number;
  /** When failed: the one-line reason. */
  reason: string;
  /** Failed only: 'move' when the app must move to Applications first; its retry moves it. */
  fix?: 'move';
  /** The version an offered or running update installs, '' when there is none or the source does not say. */
  version: string;
  /** What the offered update changes, newest first; empty when the source does not say. */
  notes: string[];
  /** Where GitHub shows what the offered update changes: its release, else the commits it brings; '' when the source has neither. */
  page: string;
  /** The offered update is downloaded: its restart installs it at once. */
  downloaded: boolean;
  /** An update that goes through the master first, and its step: the master's, then this Mac's; absent for any other. */
  chain?: 'master' | 'mac';
  /** The version this app was updated to at its last restart, shown once; '' for none. */
  updated?: string;
}
export type UpdateAct = 'restart' | 'later' | 'retry' | 'skip' | 'details';
export const UPDATE_ACTS: readonly UpdateAct[] = ['restart', 'later', 'retry', 'skip', 'details'];

/** How much of the update's download is done, 0 to 100, while it downloads or holds a downloaded update: 100 from its check through
 * the restart; undefined while it downloads none. */
export function downloadPct(v: UpdateView): number | undefined {
  if (v.phase === 'preparing' && v.step === 'Downloading') return Math.min(100, Math.max(0, Math.floor(v.fraction * 100)));
  if (v.phase === 'preparing' && (v.step === 'Checking' || v.step === 'Restarting')) return 100;
  if ((v.phase === 'ready' || v.phase === 'later') && v.downloaded) return 100;
  return undefined;
}

/** The download progress to tell its daemon, given the one told last: a move of under 5 points tells the last one again, so the
 * call or file it goes in changes only on a step of 5 or at 100. */
export function pctToTell(told: number | undefined, now: number | undefined): number | undefined {
  if (now === undefined || told === undefined || now === 100 || Math.abs(now - told) >= 5) return now;
  return told;
}

/** A Later is asked about again after this long (an update that is still waiting is raised once a day, never as a second window). */
export const REMIND_MS = 24 * 3_600_000;

/** A failure in plain words; the raw text stays in the log (Details). */
export function plainReason(raw: string): string {
  if (/ENOSPC|no space left/i.test(raw)) return 'Disk full';
  if (/ENOTFOUND|ECONNREFUSED|ECONNRESET|ETIMEDOUT|EAI_AGAIN/.test(raw)) return 'No internet';
  if (/EACCES|EPERM|permission denied/i.test(raw)) return 'Not allowed to write files';
  return 'Update did not finish';
}

/** A failed update is tried again after this long, twice as long after each failure in a row, up to RETRY_MAX_MS. */
export const RETRY_MS = 10 * 60_000;
export const RETRY_MAX_MS = 60 * 60_000;

export class UpdateFlow {
  view: UpdateView = { phase: 'idle', step: '', fraction: 0, reason: '', version: '', notes: [], page: '', downloaded: false, updated: '' };
  /** The version a ready (or put-off) update installs, '' when none is or the updater does not say. */
  readyVersion = '';
  private gotVersion = '';
  /** The command output behind a failure, for "Details". */
  log = '';
  private listeners: (() => void)[] = [];
  private restartFn: () => void = () => undefined;
  private retryFn: () => void = () => undefined;
  private laterAt = 0;
  /** The version Skip this version was pressed on, and where it is kept. */
  private skipped = '';
  private keepSkipped: (version: string) => void = () => undefined;
  private now: () => number;
  private after: (fn: () => void, ms: number) => () => void;
  private cancelRetry: () => void = () => undefined;
  private failures = 0;
  constructor(
    now: () => number = Date.now,
    after: (fn: () => void, ms: number) => () => void = (fn, ms) => {
      const t = setTimeout(fn, ms);
      t.unref();
      return () => clearTimeout(t);
    },
  ) {
    this.now = now;
    this.after = after;
  }

  onChange(f: () => void): void {
    this.listeners.push(f);
  }
  /** The offer stays on the view while it is being installed or failed, so what it changes can still be read. */
  private set(view: Omit<UpdateView, 'version' | 'notes' | 'page' | 'downloaded' | 'chain' | 'updated'>): void {
    this.cancelRetry();
    if (view.phase !== 'ready' && view.phase !== 'later') this.readyVersion = '';
    const offer =
      view.phase === 'idle'
        ? { version: '', notes: [], page: '' }
        : { version: this.view.version, notes: this.view.notes, page: this.view.page };
    const next = { ...offer, ...view };
    const chain = view.phase === 'idle' ? undefined : this.view.chain;
    this.view = { ...next, downloaded: this.got(next.version), chain, updated: this.view.updated };
    for (const f of this.listeners) f();
  }
  private got = (version: string) => version !== '' && version === this.gotVersion;

  /** `version` needs only the restart ('' for none); the phase and a failure's timer stand. */
  downloaded(version: string): void {
    this.gotVersion = version;
    const downloaded = this.got(this.view.version);
    if (downloaded === this.view.downloaded) return;
    this.view = { ...this.view, downloaded };
    for (const f of this.listeners) f();
  }

  /** The update under way goes through the master first; `step` is where it is now. Ends with the update (idle). */
  chained(step: 'master' | 'mac'): void {
    if (this.view.chain === step) return;
    this.view = { ...this.view, chain: step };
    for (const f of this.listeners) f();
  }

  /** This app runs `version`, the update it restarted for. */
  updated(version: string): void {
    this.view = { ...this.view, updated: version };
    for (const f of this.listeners) f();
  }

  /** The skipped version as kept, and how a new skip is kept. */
  skipping(version: string, keep: (version: string) => void): void {
    this.skipped = version;
    this.keepSkipped = keep;
  }

  idle(): void {
    this.failures = 0;
    if (this.view.phase !== 'idle') this.set({ phase: 'idle', step: '', fraction: 0, reason: '' });
  }
  /** `version` is what is being installed and `page` where its changes are, for an update that was not offered here first; a build has none. */
  preparing(step: string, fraction: number, { version = '', page = '' }: { version?: string; page?: string } = {}): void {
    this.about(version, page);
    this.set({ phase: 'preparing', step, fraction, reason: '' });
  }
  /** What the view is about from now on; '' keeps what it has. */
  private about(version: string, page: string): void {
    if (version && version !== this.view.version) this.view = { ...this.view, version, notes: [], page };
  }
  /** The update can be installed: the restart button runs `restart`, which installs `version`; `notes` say what it changes. */
  ready({
    restart,
    version = '',
    notes = [],
    page = '',
  }: {
    restart: () => void;
    version?: string;
    notes?: string[];
    page?: string;
  }): void {
    if (version && version === this.skipped) return this.idle();
    this.failures = 0;
    this.restartFn = restart;
    this.readyVersion = version;
    this.view = { ...this.view, version, notes, page };
    this.set({ phase: 'ready', step: '', fraction: 0, reason: '' });
  }
  /** Try again runs `retry`. The timer runs `again`, `retry` by default: a source whose Try again restarts the app gives one that only checks again.
   * `version` and `page` are what failed, for a failure of something other than what the view shows. */
  failed({
    reason,
    retry,
    log = '',
    again = retry,
    version = '',
    page = '',
  }: {
    reason: string;
    retry: () => void;
    log?: string;
    again?: () => void;
    version?: string;
    page?: string;
  }): void {
    this.about(version, page);
    this.retryFn = retry;
    this.log = log || reason;
    this.set({ phase: 'failed', step: '', fraction: 0, reason: plainReason(reason) });
    this.cancelRetry = this.after(again, Math.min(RETRY_MS * 2 ** this.failures++, RETRY_MAX_MS));
  }
  /** The app runs outside Applications and could not move there itself: the retry moves it. Not retried by the timer. */
  misplaced(move: () => void): void {
    this.retryFn = move;
    this.set({ phase: 'failed', step: '', fraction: 0, reason: 'Move Handline to Applications first', fix: 'move' });
  }
  /** "Later": the toast goes and the bell keeps the row. Only a ready update can be put off. */
  later(): void {
    if (this.view.phase !== 'ready') return;
    this.laterAt = this.now();
    this.set({ ...this.view, phase: 'later' });
  }
  /** Only an offer that names its version can be skipped; the next newer one is offered as usual. */
  private skip(): void {
    const v = this.view.version;
    if (!v || (this.view.phase !== 'ready' && this.view.phase !== 'later')) return;
    this.skipped = v;
    this.keepSkipped(v);
    this.idle();
  }
  /** A put-off update comes back once a day: true when it was raised again. */
  remind(): boolean {
    if (this.view.phase !== 'later' || this.now() - this.laterAt < REMIND_MS) return false;
    this.set({ ...this.view, phase: 'ready' });
    return true;
  }
  /** What a button of the notice or the menu does. `details` is the owner's: it opens the log. */
  act(what: UpdateAct): void {
    if (what === 'later') this.later();
    else if (what === 'skip') this.skip();
    else if (what === 'restart' && (this.view.phase === 'ready' || this.view.phase === 'later')) this.restartFn();
    else if (what === 'retry' && this.view.phase === 'failed') this.retryFn();
  }
}
