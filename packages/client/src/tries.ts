// The reconnect loop: each try has a deadline, as after a sleep a step may never answer, and a wake cuts a try or a wait short.

/** How long one reconnect try may take to connect, say hello and subscribe. */
export const TRY_MS = 10_000;

export type Backoff = { minMs: number; maxMs: number; tryMs?: number | (() => number) };

/** The waits between reconnect tries when a client names none. */
export const RECONNECT = { minMs: 250, maxMs: 5000 };

/** The deadline of the try about to start. */
export const tryMsOf = (r: Pick<Backoff, 'tryMs'> | undefined): number => (typeof r?.tryMs === 'function' ? r.tryMs() : r?.tryMs) ?? TRY_MS;

export class Tries {
  private cut: (() => void) | null = null;
  private woke = false;

  /** Tries `open` until it succeeds or `stopped`; each failure but a woken one goes to `failed` and is waited out, the wait doubling. */
  async loop(
    r: Backoff,
    s: { stopped: () => boolean; open: () => Promise<void>; drop: () => void; failed: (e: unknown) => void },
  ): Promise<void> {
    let delay = r.minMs;
    this.takeWake();
    while (!s.stopped()) {
      try {
        return await this.once(s, tryMsOf(r));
      } catch (e) {
        if (s.stopped()) return;
        if (!this.woke) s.failed(e);
        if (s.stopped()) return;
        if (!this.woke) await this.pause(delay);
        delay = this.takeWake() ? r.minMs : Math.min(delay * 2, r.maxMs);
      }
    }
  }

  /** Runs `open`; past `ms`, or when woken, calls `drop` to end it and rejects. */
  async once({ open, drop }: { open: () => Promise<void>; drop: () => void }, ms: number): Promise<void> {
    let timer: ReturnType<typeof setTimeout> | undefined;
    let cut: (() => void) | null = null;
    const stop = new Promise<never>((_, no) => {
      const end = (why: string) => {
        clearTimeout(timer);
        this.uncut(cut);
        drop();
        no(new Error(why));
      };
      timer = setTimeout(() => end(`no answer in ${ms / 1000} s`), ms);
      this.cut = cut = () => end('woke');
    });
    try {
      await Promise.race([open(), stop]);
    } finally {
      clearTimeout(timer);
      this.uncut(cut);
    }
  }

  /** Lets go of `cut` only while it is still the one to call: a start and a reconnect may overlap. */
  private uncut(cut: (() => void) | null): void {
    if (this.cut === cut) this.cut = null;
  }

  /** Waits `ms`, or until woken. */
  private pause(ms: number): Promise<void> {
    return new Promise((ok) => {
      const done = () => {
        clearTimeout(timer);
        this.uncut(done);
        ok();
      };
      const timer = setTimeout(done, ms);
      this.cut = done;
    });
  }

  wake(): void {
    this.woke = true;
    this.cut?.();
  }

  /** Whether it was woken since last asked. */
  takeWake(): boolean {
    const w = this.woke;
    this.woke = false;
    return w;
  }
}
