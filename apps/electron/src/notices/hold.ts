// The notices this Mac holds for its next batch (notices/schedule.ts says when): one timer to the earliest, one notice for the batch.
import { allowedKinds, batchText, shownAt, shownAtCalm, type NoticeKind, type NoticeSettings } from '#src/notices/schedule.ts';

/** What the hold needs of time; Electron's timers and the system clock outside the tests. */
export interface HoldClock {
  now(): number;
  /** Runs `f` after `ms`; the returned function cancels it. */
  after(ms: number, f: () => void): () => void;
}

export const systemClock: HoldClock = {
  now: () => Date.now(),
  after: (ms, f) => {
    const t = setTimeout(f, ms);
    t.unref();
    return () => clearTimeout(t);
  },
};

/** What goes out together: the one notice's words and the ids of the notices it stands for. */
export interface Batch {
  title: string;
  body: string;
  ids: string[];
}

/** The longest one timer waits: the platform's timers are 32-bit. */
const LONGEST = 2 ** 30;

interface Held {
  kind: NoticeKind;
  at: number;
  /** The daemon the notice came from, whose stillness releases it early. */
  board: string;
}

export class NoticeHold {
  private settings: () => NoticeSettings;
  private tz: () => string;
  private clock: HoldClock;
  private release: (batch: Batch) => void;
  private changed: () => void;
  private dropped: (ids: string[]) => void;
  private calmOf: (boards: string[]) => number | null;
  private held = new Map<string, Held>();
  private cancel: (() => void) | null = null;
  constructor(o: {
    settings: () => NoticeSettings;
    tz?: () => string;
    clock?: HoldClock;
    /** The batch is due: show it as one notice . */
    release: (batch: Batch) => void;
    /** What `next` says changed. */
    changed?: () => void;
    /** These held notices are not to be shown any more (the level no longer lets their kind through). */
    dropped?: (ids: string[]) => void;
    /** When every one of these daemons had been still for long enough, in epoch milliseconds; null while one of them is not. */
    calm?: (boards: string[]) => number | null;
  }) {
    this.settings = o.settings;
    this.tz = o.tz ?? (() => Intl.DateTimeFormat().resolvedOptions().timeZone);
    this.clock = o.clock ?? systemClock;
    this.release = o.release;
    this.changed = o.changed ?? (() => undefined);
    this.dropped = o.dropped ?? (() => undefined);
    this.calmOf = o.calm ?? (() => null);
  }

  /** What to do with a notice of `kind` that opens now: `drop` (the level lets none of its kind through), `now`, or `held` for the batch. */
  admit(id: string, kind: NoticeKind | null, board = 'own'): 'drop' | 'now' | 'held' {
    this.held.delete(id);
    const s = this.settings();
    if (kind === null) return 'now';
    if (!allowedKinds(s).includes(kind)) {
      this.arm();
      return 'drop';
    }
    const now = this.clock.now();
    if (shownAt(s, this.tz(), now) <= now) {
      this.arm();
      return 'now';
    }
    this.held.set(id, { kind, at: now, board });
    this.arm();
    return 'held';
  }

  /** The item closed: a notice held for it is not shown. */
  withdraw(id: string): void {
    if (this.held.delete(id)) this.arm();
  }

  /** The settings changed, or the Mac woke: what is held is placed again by the new rule, and what is due goes out. */
  rearm(): void {
    const s = this.settings();
    const allowed = allowedKinds(s);
    const gone = [...this.held].filter(([, h]) => !allowed.includes(h.kind)).map(([id]) => id);
    for (const id of gone) this.held.delete(id);
    this.arm();
    if (gone.length > 0) this.dropped(gone);
  }

  /** When the batch a notice opening now would join is shown, and how many wait. */
  next(): { next_at: string | null; waiting: number } {
    const s = this.settings();
    const at = allowedKinds(s).length === 0 ? null : new Date(shownAt(s, this.tz(), this.clock.now())).toISOString();
    return { next_at: at, waiting: this.held.size };
  }

  stop(): void {
    this.cancel?.();
    this.cancel = null;
    this.held.clear();
  }

  /** When the batch is due for this notice: its slot, or the moment every daemon with a notice held has been still, whichever is first. */
  private dueOf(h: Held): number {
    return shownAtCalm(this.settings(), this.tz(), {
      opened: h.at,
      calm: this.calmOf([...new Set([...this.held.values()].map((x) => x.board))]),
    });
  }

  /** Goes out with what is due, then waits for the earliest of the rest. */
  private arm(): void {
    this.cancel?.();
    this.cancel = null;
    const now = this.clock.now();
    const due = [...this.held].filter(([, h]) => this.dueOf(h) <= now);
    const counts: Partial<Record<NoticeKind, number>> = {};
    for (const [id, h] of due) {
      counts[h.kind] = (counts[h.kind] ?? 0) + 1;
      this.held.delete(id);
    }
    if (this.held.size > 0) {
      const dues = [...this.held.values()].map((h) => this.dueOf(h));
      const wait = Math.max(Math.min(...dues) - now, 0);
      this.cancel = this.clock.after(Math.min(wait, LONGEST), () => this.arm());
    }
    this.changed();
    if (due.length > 0) this.release({ ...batchText(counts), ids: due.map(([id]) => id) });
  }
}
