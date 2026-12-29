// The installed app's own update: reads its channel's update file for its architecture on the channel's newest release, offers
// a newer build (update-flow.ts), then downloads, checks, prepares and swaps the app (swap.ts). Kept behind PkgUpdater so
// electron-updater can replace it once there is a Developer ID (Squirrel.Mac refuses an ad-hoc signed update).
import type { UpdateLooked } from '@handline/app-core/shared';
import { Install } from '#src/pkg-install.ts';
import { Ahead, type Prepared, type Say, type Taken } from '#src/pkg-ahead.ts';
import type { UpdateFlow } from '#src/update-flow.ts';

export interface PkgUpdater {
  check(): Promise<void>;
}

export interface Latest {
  version: string;
  /** The zip, relative to the address the yml is at. */
  path: string;
  /** Base64, as electron-builder writes it. */
  sha512: string;
  /** The release it was read from when it is not the channel's newest (a version asked for by its number). */
  base?: string;
}

/** The three top-level keys of latest-mac.yml that matter (the file is flat enough that a YAML parser would only be weight). Null when one is missing. */
export function parseLatest(yml: string): Latest | null {
  const top = (key: string) => new RegExp(`^${key}:\\s*(?<value>.+?)\\s*$`, 'm').exec(yml)?.groups?.value?.replace(/^['"]|['"]$/g, '');
  const version = top('version');
  const path = top('path');
  const sha512 = top('sha512');
  return version && path && sha512 ? { version, path, sha512 } : null;
}

const nums = (v: string) => (v.split('-')[0] ?? '').split('.').map((n) => Number(n) || 0);

/** Whether `candidate` is a later version than `current`; a pre-release suffix ("0.0.0-dev") is earlier than the same numbers without one. */
export function isNewer(candidate: string, current: string): boolean {
  const a = nums(candidate);
  const b = nums(current);
  for (let i = 0; i < Math.max(a.length, b.length); i++) {
    const d = (a[i] ?? 0) - (b[i] ?? 0);
    if (d !== 0) return d > 0;
  }
  return current.includes('-') && !candidate.includes('-');
}

/** Whether `candidate` is built from later code than `current`: release numbers are 0.<main commit count>.<n>, so only a higher major or
 * minor is later code; the same minor is the same code again (or a build of an older Stable cut), and is never offered. */
export function isLaterCode(candidate: string, current: string): boolean {
  const [a0 = 0, a1 = 0] = nums(candidate);
  const [b0 = 0, b1 = 0] = nums(current);
  return a0 !== b0 ? a0 > b0 : a1 > b1;
}

/** Whether the app runs from anywhere but /Applications, a translocated copy (opened from Downloads or a disk image) included. */
export const misplaced = ({ inApplications, appPath }: { inApplications: boolean; appPath: string }): boolean =>
  !inApplications || appPath.includes('/AppTranslocation/');
/** A built app outside /Applications moves there at start; an unpackaged one never does. */
export const moveAtStart = ({
  packaged,
  inApplications,
  appPath,
}: {
  packaged: boolean;
  inApplications: boolean;
  appPath: string;
}): boolean => packaged && misplaced({ inApplications, appPath });

/** The channel the app reads, and whether the person moved it off the one the build was made for. */
export interface Where {
  channel: string;
  switched: boolean;
}

/** A channel's newest release: its download address and the update file this app reads there. */
export interface Release {
  base: string;
  file: string;
}

export type VersionInstall = 'installing' | 'none' | { error: string };

const failureReason = (error: unknown): string => (error instanceof Error ? error.message : String(error));

export interface PkgPorts {
  /** The version of the app that runs. */
  current(): string;
  /** The architecture of the app that runs: the file it reads and the build it takes are its own. */
  arch(): 'arm64' | 'x64';
  text(url: string): Promise<string>;
  /** Saves the file; `progress` is called with 0 to 1. */
  download(url: string, progress: (fraction: number) => void): Promise<string>;
  sha512(file: string): Promise<string>;
  /** Removes a download that will not be used. */
  discard(zip: string): void;
  /** Unpacks the zip beside the installed app and returns the new Handline.app's path. */
  stage(zip: string): Promise<string>;
  /** True when nothing on screen would be lost by asking. */
  idle(): Promise<boolean>;
  /** The app runs outside /Applications, where an update cannot write. */
  misplaced(): boolean;
  /** Moves the app to /Applications and starts it there, the update going on at its start; false when it could not. */
  move(): boolean;
  /** Puts the staged app in place of the installed one, moves the daemon onto it and starts it. Rejects with the reason, and the old app is still in place then. */
  swapAndRestart(staged: string): Promise<void>;
}

/** Offers a newer build when the app is idle, with a link to what it changes; the check reads only the yml. Nothing is downloaded until the
 * person presses the button: then it is downloaded, checked, unpacked, swapped in and started, in one go. With `ahead` on (Settings), what can be done before the restart is done as soon as a release is found,
 * offered or not: the press only swaps and starts. */
export class SelfUpdater implements PkgUpdater {
  private busy = false;
  /** What is being installed and why: a second press must not start another install, whose swap would remove the only copy of the old app. */
  readonly install: Install;
  private ports: PkgPorts;
  private flow: UpdateFlow;
  /** The channel the person is on, asked at each check: it can change between two. */
  private where: () => Where;
  /** A channel's newest release, null when it has none. */
  private find: (channel: string) => Promise<Release | null>;
  /** One version's release, null when there is none. */
  private findVersion: (version: string) => Promise<Release | null>;
  /** While this app follows a master (pkg-follow.ts), its own channel offers nothing. The first ask can come during any wait, and what the view
   * shows by then is the master's: a channel read asks again after its last wait and then does nothing. */
  private following: () => boolean;
  /** The newer version the channel had at the last check, offered or not ('' for none), and who is told when it changes. */
  known = '';
  private knownSubs: (() => void)[] = [];
  /** The release last found, and its channel. */
  private at: (Release & { channel: string }) | null = null;
  /** Right after a move an update asked for: the staged update goes in at once, with no second press. */
  private auto: boolean;
  private ahead: Ahead;
  private staging: Promise<unknown> = Promise.resolve();
  constructor({
    ports,
    flow,
    where,
    find,
    findVersion = async () => null,
    following = () => false,
    auto = false,
    aheadOn = () => false,
  }: {
    ports: PkgPorts;
    flow: UpdateFlow;
    where: () => Where;
    find: (channel: string) => Promise<Release | null>;
    findVersion?: (version: string) => Promise<Release | null>;
    following?: () => boolean;
    auto?: boolean;
    aheadOn?: () => boolean;
  }) {
    this.ports = ports;
    this.flow = flow;
    this.where = where;
    this.find = find;
    this.findVersion = findVersion;
    this.following = following;
    this.auto = auto;
    this.install = new Install(
      flow,
      (want, version, turn) => void (want.from === 'channel' ? this.goChannel(turn) : this.goVersion(turn, version)),
      () => this.checkAgain(),
    );
    this.ahead = new Ahead({
      on: () => aheadOn() && !this.going() && !ports.misplaced(),
      base: () => this.where().channel,
      prepare: (latest, say, live) => this.prepare(latest, say, live),
      downloaded: (version) => flow.downloaded(version),
      discard: (p) => ports.discard(p.zip),
    });
  }
  private going = () => this.install.busy();
  private base = () => (this.at?.base ?? '').replace(/\/+$/, '');

  /** Finds the channel's newest release. */
  private async locate(): Promise<Release | null> {
    const channel = this.where().channel;
    const found = await this.find(channel);
    this.at = found && { ...found, channel };
    return found;
  }

  /** The release of the channel in use: the one last found, found again when the person picked another channel since. */
  private async release(): Promise<void> {
    if (this.at?.channel !== this.where().channel) await this.locate();
  }

  /** The release last read, '' before the first. */
  source(): string {
    return this.base();
  }

  onKnown(f: () => void): void {
    this.knownSubs.push(f);
  }

  private know(version: string): void {
    if (version === this.known) return;
    this.known = version;
    for (const f of this.knownSubs) f();
  }

  /** Installs exactly `version` at once, read from its own release, whichever channel it was built for: what the master asks of
   * this Mac, or of the master's own app its Update. */
  async installVersion(version: string, may?: () => boolean): Promise<VersionInstall> {
    const now = this.install.state;
    if (now.at === 'installing' || now.at === 'asking') {
      if (now.version !== version) return { error: `version ${now.version} is already installing` };
      if (!may) this.install.pressed();
      return 'installing';
    }
    if (version === this.ports.current()) return 'none';
    const turn = this.install.begin({ from: 'master', version }, version, may);
    if (turn === null) return 'installing';
    return this.goVersion(turn, version);
  }

  /** Reads exactly the version requested by this Mac or its master. */
  private async readVersion(version: string): Promise<Latest> {
    const at = await this.findVersion(version);
    if (!at) throw new Error(`GitHub has no Mac update for version ${version} on this architecture`);
    const base = at.base.replace(/\/+$/, '');
    const latest = parseLatest(await this.ports.text(`${base}/${at.file}`));
    if (latest?.version !== version) throw new Error(`the Mac update file for version ${version} is invalid`);
    return { ...latest, base };
  }

  /** Settings turned downloading ahead off. */
  aheadOff(): void {
    if (!this.going()) this.ahead.cancel();
  }

  /** A person pressed Update with none offered: the release is read now and a newer build installed at once, skipped or not, with no
   * idle question (they are there); says what came of it. A release file that names no build is a failed look, not none. */
  async lookNow(): Promise<UpdateLooked> {
    if (this.following()) return 'none';
    if (this.going() || this.flow.view.phase === 'preparing') {
      this.install.pressed();
      return 'installing';
    }
    try {
      const at = await this.locate();
      if (!at) return 'none';
      const latest = parseLatest(await this.ports.text(`${this.base()}/${at.file}`));
      if (this.following()) return 'none';
      if (!latest) return 'failed';
      if (!this.isNext(latest)) return 'none';
      void this.start(latest);
      return 'installing';
    } catch {
      return this.following() ? 'none' : 'failed';
    }
  }

  async check(): Promise<void> {
    if (this.following()) return this.know('');
    this.flow.remind();
    if (!this.going()) this.ahead.dropStale();
    const phase = this.flow.view.phase;
    // Later, installing, or offered already (a newer release than the one offered is offered instead).
    if (this.busy || this.going() || (phase !== 'idle' && phase !== 'failed' && phase !== 'ready')) return;
    this.busy = true;
    try {
      const latest = await this.read();
      const auto = this.auto;
      this.auto = false; // only the first check after a move that reads the release goes in by itself
      if (this.following()) return this.know('');
      this.know(latest?.version ?? '');
      if (!latest) return;
      // Right after a move the person already pressed Update: it goes in at once.
      if (auto) return await this.start(latest);
      this.ahead.start(latest);
      if (latest.version === this.flow.readyVersion) return;
      const idle = await this.ports.idle();
      if (this.following()) return this.know('');
      if (idle) this.offer(latest); // else owed: the next check offers again
    } catch {
      // Offline, or the release is being replaced: the next check tries again.
      if (this.following()) this.know('');
    } finally {
      this.busy = false;
    }
  }

  /** The release as it is now, or null when it offers nothing newer. */
  private async read(): Promise<Latest | null> {
    const at = await this.locate();
    if (!at) return null;
    const latest = parseLatest(await this.ports.text(`${this.base()}/${at.file}`));
    return latest && this.isNext(latest) ? latest : null;
  }

  /** Only later code is the update, on a channel just switched to as on the one kept: a version's minor is its main commit count, so an
   * equal or lower one is the same code or older, and is never installed. A Mac lent to a master takes the master's version by installVersion. */
  private isNext(latest: Latest): boolean {
    return isLaterCode(latest.version, this.ports.current());
  }

  private offer(latest: Latest): void {
    if (this.going()) return; // pressed while the check read: the install's own view stands
    this.install.offered({ from: 'channel' }, latest.version);
    this.flow.ready({ restart: () => void this.start(latest), version: latest.version, page: releasePage(this.base()) });
  }

  private move(): void {
    if (!this.ports.move()) this.flow.misplaced(() => this.move());
  }

  /** The channel's release, installed by the button, a person's look, or the first check after a move. */
  private start(latest: Latest): Promise<void> {
    if (this.ports.misplaced()) return Promise.resolve(this.move());
    const turn = this.install.begin({ from: 'channel' }, latest.version);
    if (turn !== null) return this.go(turn, latest);
    this.install.pressed(); // a person's press while an install they did not ask for runs
    return Promise.resolve();
  }

  /** The channel's newest, read again, installed in `turn` (Try again of a channel's failure). */
  private async goChannel(turn: number): Promise<void> {
    if (this.following()) return this.install.none(turn); // the master's version, not this channel's
    try {
      const latest = await this.read();
      if (!this.install.mine(turn)) return;
      if (this.following() || !latest) return this.install.none(turn);
      await this.go(turn, latest);
    } catch (e) {
      this.install.fail(turn, { reason: failureReason(e), version: this.install.state.at === 'none' ? '' : this.install.state.version });
    }
  }

  /** Exactly `version`, read from its own release and installed in `turn`; says what came of the read. */
  private async goVersion(turn: number, version: string): Promise<VersionInstall> {
    try {
      const latest = await this.readVersion(version);
      if (!this.install.mine(turn)) return { error: 'the update was put aside' };
      void this.go(turn, latest);
      return 'installing';
    } catch (error) {
      this.install.fail(turn, { reason: failureReason(error), version });
      return { error: failureReason(error) };
    }
  }

  /** Download, check, unpack, swap and start. A failure says why, with Try again, which reads the release again first. Outside /Applications nothing can
   * be staged beside the app: `start` moves it first, and the moved app updates as it starts. */
  private async go(turn: number, offered: Latest): Promise<void> {
    this.install.running(turn);
    let taken: Taken | undefined;
    try {
      const say: Say = (step, f, now) => {
        taken = now;
        this.install.say(turn, { step, fraction: f }, now);
      };
      const ready = (await this.ahead.take(offered, say)) ?? (await this.prepare(offered, say));
      say('Restarting', 1, ready);
      if (!this.install.restarts(turn)) return this.ports.discard(ready.zip);
      await this.ports.swapAndRestart(ready.staged);
    } catch (e) {
      this.install.fail(turn, {
        reason: failureReason(e),
        version: taken?.version ?? offered.version,
        page: taken?.page ?? releasePage(offered.base ?? this.base()),
      });
    }
  }

  /** Downloads, checks and unpacks. One unpacking at a time: they share a folder. `live` false by then: what came is dropped. */
  private async prepare(offered: Latest, say: Say, live: () => boolean = () => true): Promise<Prepared> {
    const latest = await this.fetch(offered, say, { reread: true });
    try {
      if (!live()) throw new Error('no longer wanted');
      say('Checking', 1, latest);
      if ((await this.ports.sha512(latest.zip)) !== latest.sha512) throw new Error('the download does not match its checksum');
      const stage = this.staging.then(() => {
        if (!live()) throw new Error('no longer wanted');
        return this.ports.stage(latest.zip);
      });
      this.staging = stage.catch(() => undefined);
      return { version: latest.version, page: latest.page, staged: await stage, zip: latest.zip };
    } catch (e) {
      this.ports.discard(latest.zip);
      throw e;
    }
  }

  /** `reread`: a zip gone from the release (its channel moved on) reads the release once more and takes what it names. */
  private async fetch(latest: Latest, say: Say, { reread }: { reread: boolean }): Promise<Latest & Taken & { zip: string }> {
    const taken = { version: latest.version, page: releasePage(latest.base ?? this.base()) };
    say('Downloading', 0, taken);
    try {
      if (!latest.base) await this.release();
      const base = latest.base ?? this.base();
      return { ...latest, ...taken, zip: await this.ports.download(`${base}/${latest.path}`, (f) => say('Downloading', f, taken)) };
    } catch (e) {
      const now = reread && !latest.base && /\b404\b/.test(String(e instanceof Error ? e.message : e)) ? await this.read() : null;
      if (!now || now.path === latest.path) throw e;
      return this.fetch(now, say, { reread: false });
    }
  }

  /** A channel failure's timer. Following a master since: put aside, so that the master's version goes in. */
  private checkAgain(): void {
    if (this.following()) this.install.drop();
    else void this.check();
  }
}

/** A GitHub release's page from its download address (…/releases/download/<tag> → …/releases/tag/<tag>); '' for any other source. */
export const releasePage = (base: string): string =>
  /\/releases\/download\/[^/]+$/.test(base) ? base.replace('/releases/download/', '/releases/tag/') : '';

/** The bundle this process runs, named as it would be in /Applications: `Handline.app` out of `.../Handline.app/Contents/MacOS/Handline`. */
export const bundleName = (exePath: string): string | null => /(?<name>[^/]+\.app)\/Contents\/MacOS\//.exec(exePath)?.groups?.name ?? null;

/** Whether an app of that name is already in /Applications (or the bundle cannot be named, which no move may start from). Another macOS user's app there is not ours to replace: Electron's own move, once it needs
 * the administrator's password to write there, removes what is there before it copies itself in, whatever the conflict handler answers. */
export const installedThere = (exePath: string, exists: (p: string) => boolean): boolean => {
  const name = bundleName(exePath);
  return name === null || exists(`/Applications/${name}`);
};
