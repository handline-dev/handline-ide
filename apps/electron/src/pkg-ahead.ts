// Downloading an update in advance: a found release is downloaded, checked and unpacked in the background, at most one at a time, and the press takes it.
// A failure is silent: the next check tries again, and a press downloads as if there had been none.
import type { Latest } from '#src/pkg-update.ts';

/** The release being taken, which a reread can make a newer one than was asked for, and its page. */
export interface Taken {
  version: string;
  page: string;
}
export interface Prepared extends Taken {
  staged: string;
  zip: string;
}
export type Say = (step: string, fraction: number, taken: Taken) => void;

export interface AheadDeps {
  on(): boolean;
  /** The address in use: what was prepared from another one is not used. */
  base(): string;
  prepare(latest: Latest, say: Say, live: () => boolean): Promise<Prepared>;
  /** The version that only needs the restart, '' for none. */
  downloaded(version: string): void;
  /** Removes what a dropped job downloaded. */
  discard(p: Prepared): void;
}

interface Job {
  base: string;
  /** The release it was started for, and the one prepared: a newer one when the first was gone from the release by then. */
  asked: string;
  version: string;
  going: boolean;
  /** How far along it is, as last said. */
  last: Parameters<Say> | null;
  /** Where a press that waits on this job is told how far along it is. */
  say: Say | null;
  done: Promise<Prepared | null>;
}

// `asked`: after a 404 the job may have prepared a newer release than the one offered; the press then installs that newer one, whose
// checksum it checked, and the restart shows its version. A version asked for by its number (`base`) is only ever that one.
const serves = (job: Job, latest: Latest) => job.version === latest.version || (!latest.base && job.asked === latest.version);

export class Ahead {
  private job: Job | null = null;
  private d: AheadDeps;
  constructor(d: AheadDeps) {
    this.d = d;
  }

  /** A release of another channel is not the one to install. */
  dropStale(): void {
    if (this.job && this.job.base !== this.d.base()) this.drop();
  }

  /** The setting turned off: what is prepared or under way is let go, and its files removed. */
  cancel(): void {
    if (this.job) this.drop();
  }

  private drop(): void {
    const job = this.job;
    this.job = null;
    this.d.downloaded('');
    // A job under way removes its own files when it sees it is no longer live; one prepared is removed here.
    if (job && !job.going) void job.done.then((p) => p && this.d.discard(p));
  }

  /** Nothing while one is being prepared (the next check comes back for a newer one) or when this one is. */
  start(latest: Latest): void {
    if (!this.d.on()) return;
    this.dropStale();
    if (this.job && (this.job.going || serves(this.job, latest))) return;
    this.drop();
    const job: Job = {
      base: this.d.base(),
      asked: latest.version,
      version: latest.version,
      going: true,
      last: null,
      say: null,
      done: Promise.resolve(null),
    };
    this.job = job;
    job.done = this.run(job, latest);
  }

  private async run(job: Job, latest: Latest): Promise<Prepared | null> {
    const live = () => this.job === job && job.base === this.d.base();
    const say: Say = (...now) => {
      job.version = now[2].version;
      job.last = now;
      job.say?.(...now);
    };
    try {
      const got = await this.d.prepare(latest, say, live);
      if (!live()) {
        this.d.discard(got);
        if (this.job === job) this.drop();
        return null;
      }
      this.d.downloaded(got.version);
      return got;
    } catch {
      if (this.job === job) this.drop();
      return null;
    } finally {
      job.going = false;
    }
  }

  /** The press: what is prepared, waited for when it is still under way; null when there is none for
   * `offered`, so the press prepares its own. It is used once. */
  async take(offered: Latest, say: Say): Promise<Prepared | null> {
    this.dropStale();
    const job = this.job;
    if (!job) return null;
    if (!serves(job, offered)) {
      this.drop();
      return null;
    }
    let movedOn: (none: null) => void = () => undefined;
    const moved = new Promise<null>((res) => (movedOn = res));
    if (job.going) {
      if (job.last) say(...job.last);
      job.say = (...now) => (serves(job, offered) ? say(...now) : movedOn(null));
    }
    const got = await Promise.race([job.done, moved]);
    if (!serves(job, offered)) {
      if (this.job === job) this.drop();
      return null;
    }
    if (this.job === job) {
      this.job = null; // taken: its files are the install's now
      if (got) say('Checking', 1, got); // still downloaded while it is let go, so the progress told stays 100
      this.d.downloaded('');
    }
    return got;
  }
}
