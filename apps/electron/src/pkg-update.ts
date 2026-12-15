// The installed app's own update: reads its channel's update file for its architecture and the notes on the channel's newest release,
// offers a newer build (update-flow.ts), then downloads, checks, prepares and swaps the app (swap.ts). Kept behind PkgUpdater so
// electron-updater can replace it once there is a Developer ID (Squirrel.Mac refuses an ad-hoc signed update).
import type { UpdateLooked } from '@handline/app-core/shared';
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

/** Beside the yml on each release: what each build changed, newest first ({ builds: [{ version, notes: [...] }] }), written by the release workflow. */
export const NOTES_FILE = 'release-notes.json';

/** What updating from `current` to `next` changes: the notes of every build after `current` up to `next`, newest first. On a channel the person
 * switched to the versions are not ordered with the running one's, so only `next`'s own notes are told. Empty when the file says nothing usable. */
export function notesBetween(json: string, { current, next, switched }: { current: string; next: string; switched: boolean }): string[] {
  let builds: unknown;
  try {
    builds = (JSON.parse(json) as { builds?: unknown }).builds;
  } catch {
    return [];
  }
  if (!Array.isArray(builds)) return [];
  const out: string[] = [];
  for (const b of builds as { version?: unknown; notes?: unknown }[]) {
    const v = typeof b?.version === 'string' ? b.version : '';
    const take = switched ? v === next : v && isNewer(v, current) && !isNewer(v, next);
    if (take && Array.isArray(b.notes))
      for (const n of b.notes) if (typeof n === 'string' && n.trim() !== '' && !out.includes(n)) out.push(n);
  }
  return out;
}

/** Offers a newer build when the app is idle, with what it changes; the check reads only the yml and the notes. Nothing is downloaded until the
 * person presses the button: then it is downloaded, checked, unpacked, swapped in and started, in one go. With `ahead` on (Settings), what can be done before the restart is done as soon as a release is found,
 * offered or not: the press only swaps and starts. */
export class SelfUpdater implements PkgUpdater {
  private busy = false;
  /** The button was pressed and the update has not failed: a second press must not start another, whose swap would remove the only copy of the old app. */
  private going = false;
  /** The version being installed. */
  private goingTo = '';
  private ports: PkgPorts;
  private flow: UpdateFlow;
  /** The channel the person is on, asked at each check: it can change between two. */
  private where: () => Where;
  /** A channel's newest release, null when it has none. */
  private find: (channel: string) => Promise<Release | null>;
  /** One version's release, null when there is none. */
  private findVersion: (version: string) => Promise<Release | null>;
  /** While this app follows a master (pkg-follow.ts), its own channel offers nothing. */
  private following: () => boolean;
  /** A person's Update, put to the master (this Mac's own daemon) as a cluster update first: true when it took it, and then it has
   * this app install through app.update. */
  private press?: () => Promise<boolean>;
  /** The release offered last, which app.update installs when it asks for its version. */
  private offered: Latest | null = null;
  /** A cluster press waits for its daemon: a second press asks nothing. */
  private pressing = false;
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
    press,
    auto = false,
    aheadOn = () => false,
  }: {
    ports: PkgPorts;
    flow: UpdateFlow;
    where: () => Where;
    find: (channel: string) => Promise<Release | null>;
    findVersion?: (version: string) => Promise<Release | null>;
    following?: () => boolean;
    press?: () => Promise<boolean>;
    auto?: boolean;
    aheadOn?: () => boolean;
  }) {
    this.ports = ports;
    this.flow = flow;
    this.where = where;
    this.find = find;
    this.findVersion = findVersion;
    this.following = following;
    this.press = press;
    this.auto = auto;
    this.ahead = new Ahead({
      on: () => aheadOn() && !this.going && !ports.misplaced(),
      base: () => this.where().channel,
      prepare: (latest, say, live) => this.prepare(latest, say, live),
      downloaded: (version) => flow.downloaded(version),
      discard: (p) => ports.discard(p.zip),
    });
  }
  private base = () => (this.at?.base ?? '').replace(/\/+$/, '');
  private switched = () => this.where().switched;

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
  async installVersion(version: string): Promise<UpdateLooked> {
    if (this.going) return this.goingTo === version ? 'installing' : 'failed';
    if (version === this.ports.current()) return 'none';
    const latest = await this.readVersion(version);
    if (!latest) return 'failed';
    void this.install(latest);
    return 'installing';
  }

  /** `version`'s own release, null when it cannot be read. */
  private async readVersion(version: string): Promise<Latest | null> {
    try {
      const at = await this.findVersion(version);
      if (!at) return null;
      const base = at.base.replace(/\/+$/, '');
      const latest = parseLatest(await this.ports.text(`${base}/${at.file}`));
      return latest?.version === version ? { ...latest, base } : null;
    } catch {
      return null;
    }
  }

  /** Settings turned downloading ahead off. */
  aheadOff(): void {
    if (!this.going) this.ahead.cancel();
  }

  /** A person pressed Update with none offered: the release is read now and a newer build installed at once, skipped or not, with no
   * idle question (they are there); says what came of it. A release file that names no build is a failed look, not none. */
  async lookNow(): Promise<UpdateLooked> {
    if (this.following()) return 'none';
    if (this.going || this.flow.view.phase === 'preparing') return 'installing';
    if (this.pressing) return 'installing';
    if (await this.clusterPress()) return 'installing';
    try {
      const at = await this.locate();
      if (!at) return 'none';
      const latest = parseLatest(await this.ports.text(`${this.base()}/${at.file}`));
      if (!latest) return 'failed';
      if (!this.isNext(latest)) return 'none';
      void this.install(latest);
      return 'installing';
    } catch {
      return 'failed';
    }
  }

  async check(): Promise<void> {
    if (this.following()) return this.know('');
    this.flow.remind();
    if (!this.going) this.ahead.dropStale();
    const phase = this.flow.view.phase;
    // Later, installing, or offered already (a newer release than the one offered is offered instead).
    if (this.busy || this.going || (phase !== 'idle' && phase !== 'failed' && phase !== 'ready')) return;
    this.busy = true;
    try {
      const latest = await this.read();
      const auto = this.auto;
      this.auto = false; // only the first check after a move that reads the release goes in by itself
      this.know(latest?.version ?? '');
      if (!latest) return;
      // Right after a move the person already pressed Update: it goes in at once.
      if (auto) return await this.install(latest);
      this.ahead.start(latest);
      if (latest.version === this.flow.readyVersion || !(await this.ports.idle())) return; // owed: the next check offers again
      await this.offer(latest);
    } catch {
      /* offline, or the release is being replaced: the next check tries again */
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

  /** Another channel's builds are not ordered with this one's (Canary's numbers run ahead of Stable's): any other version is the update. */
  private isNext(latest: Latest): boolean {
    const current = this.ports.current();
    return this.switched() ? latest.version !== current : isNewer(latest.version, current);
  }

  /** The notes are told when they can be read; an update with none is still offered. */
  private async offer(latest: Latest): Promise<void> {
    let notes: string[] = [];
    try {
      notes = notesBetween(await this.ports.text(`${this.base()}/${NOTES_FILE}`), {
        current: this.ports.current(),
        next: latest.version,
        switched: this.switched(),
      });
    } catch {
      /* a release from before the notes, or offline between the two reads */
    }
    if (this.going) return; // pressed while the notes were read: the install's own view stands
    this.offered = latest;
    const restart = () => void (this.press ? this.pressed(latest) : this.install(latest));
    this.flow.ready({ restart, version: latest.version, notes, page: releasePage(this.base()) });
  }

  /** The offered update's button: the master's cluster update when it takes it, else this app alone. */
  private async pressed(latest: Latest): Promise<void> {
    if (this.pressing) return;
    if (!(await this.clusterPress())) await this.install(latest);
  }

  private async clusterPress(): Promise<boolean> {
    if (!this.press) return false;
    this.pressing = true;
    try {
      return await this.press();
    } finally {
      this.pressing = false;
    }
  }

  /** app.update of the offered version: installs it here, as the cluster update asks. */
  installOffered(version: string): boolean {
    if (this.offered?.version !== version) return false;
    void this.install(this.offered);
    return true;
  }

  private move(): void {
    if (!this.ports.move()) this.flow.misplaced(() => this.move());
  }

  /** The button: download, check, unpack, swap and start. A failure says why, with Try again, which reads the release again first; the timer only
   * checks. Outside /Applications nothing can be staged beside the app: the button moves it first, and the moved app updates as it starts. */
  private async install(offered: Latest): Promise<void> {
    if (this.ports.misplaced()) return this.move();
    if (this.going) return;
    this.going = true;
    this.goingTo = offered.version;
    let taken: Taken | undefined;
    try {
      const say: Say = (step, f, now) => {
        taken = now;
        this.goingTo = now.version;
        this.flow.preparing(step, f, now);
      };
      const ready = (await this.ahead.take(offered, say)) ?? (await this.prepare(offered, say));
      say('Restarting', 1, ready);
      await this.ports.swapAndRestart(ready.staged);
    } catch (e) {
      this.going = false;
      const asked = offered.base ? () => void this.installAgain(offered.version) : null;
      this.flow.failed({
        reason: e instanceof Error ? e.message : String(e),
        retry: asked ?? (() => void this.tryAgain()),
        log: '',
        again: asked ?? (() => this.checkAgain()),
        ...taken,
      });
    }
  }

  /** The retry of a version asked for by its number. One that cannot be read fails again, so its timer runs again. Nothing
   * once the failure was put aside, or another version failed, while it was read. */
  private async installAgain(version: string): Promise<void> {
    const latest = await this.readVersion(version);
    const { phase, version: shown } = this.flow.view;
    if (phase !== 'failed' || shown !== version) return;
    if (latest) return this.install(latest);
    this.flow.failed({ reason: `Release ${version} unreadable`, retry: () => void this.installAgain(version) });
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
    if (this.following()) this.flow.idle();
    else void this.check();
  }

  private async tryAgain(): Promise<void> {
    if (this.going) return;
    if (this.following()) return this.flow.idle(); // the master's version, not this channel's
    try {
      const latest = await this.read();
      if (!latest) return this.flow.idle();
      await this.install(latest);
    } catch (e) {
      this.flow.failed({
        reason: e instanceof Error ? e.message : String(e),
        retry: () => void this.tryAgain(),
        log: '',
        again: () => this.checkAgain(),
      });
    }
  }
}

/** A GitHub release's page from its download address (…/releases/download/<tag> → …/releases/tag/<tag>); '' for any other source. */
export const releasePage = (base: string): string =>
  /\/releases\/download\/[^/]+$/.test(base) ? base.replace('/releases/download/', '/releases/tag/') : '';
