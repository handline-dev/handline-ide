// The fake master's sign-in at the account server: signin.start answers a device code, which the fake approves by itself after a few
// seconds, as a person would on the account server's page, and a browser sign-in's code at once; signin.status with wait_s answers once that moves. Signed in, pairing links
// carry the relay (pairing.ts).
import { Later } from '#src/conn.ts';
import { invalidParams } from '#src/errors.ts';

/** How long the fake's person takes to approve the device code. */
export const APPROVE_MS = 3000;
const CODE_TTL_MS = 15 * 60_000;
export const EMAIL = 'owner@example.com';

type Pending = { user_code: string; verify_url: string; expires_at: string };

export class FakeSignIn {
  signedIn = false;
  /** Told when signedIn moves: the owner's People row carries the main's account. */
  onChange: () => void = () => {};
  private pending: Pending | null = null;
  private approval: ReturnType<typeof setTimeout> | null = null;
  private waiters: (() => void)[] = [];
  private now: () => Date;

  constructor(now: () => Date) {
    this.now = now;
  }

  status() {
    return {
      signed_in: this.signedIn,
      state: this.signedIn ? 'signed_in' : this.pending ? 'waiting' : 'signed_out',
      reason: null,
      email: this.signedIn ? EMAIL : null,
      provider: null,
      owner: this.signedIn,
      pending: this.pending,
      error: null,
    };
  }

  call(method: string, p: Record<string, unknown>, accepted: () => unknown): unknown {
    switch (method) {
      case 'signin.status':
        return this.wait(p.wait_s);
      case 'signin.start':
        return this.start(p.code);
      case 'signin.cancel':
        if (!this.pending) return { accepted: false };
        this.set(this.signedIn);
        return { accepted: true };
      case 'signin.out':
        this.set(false);
        return accepted();
    }
    return undefined;
  }

  private wait(waitS: unknown): unknown {
    if (waitS === undefined || waitS === 0) return this.status();
    if (typeof waitS !== 'number' || !Number.isInteger(waitS) || waitS < 0 || waitS > 120)
      throw invalidParams('wait_s is a whole number of seconds from 0 to 120', 'wait_s');
    return new Later(
      new Promise((done) => {
        const t = setTimeout(() => done(this.status()), waitS * 1000);
        this.waiters.push(() => {
          clearTimeout(t);
          done(this.status());
        });
      }),
    );
  }

  private start(code: unknown): unknown {
    if (typeof code === 'string' && code) this.set(true);
    if (this.signedIn || this.pending) return this.status();
    this.pending = {
      user_code: 'FECQ-UKDE',
      verify_url: 'https://accounts.example.com/device?code=FECQ-UKDE',
      expires_at: new Date(this.now().getTime() + CODE_TTL_MS).toISOString(),
    };
    this.approval = setTimeout(() => this.set(true), APPROVE_MS);
    return this.status();
  }

  private set(signedIn: boolean): void {
    if (this.approval) clearTimeout(this.approval);
    this.approval = null;
    this.pending = null;
    const moved = this.signedIn !== signedIn;
    this.signedIn = signedIn;
    if (moved) this.onChange();
    const w = this.waiters;
    this.waiters = [];
    for (const f of w) f();
  }
}
