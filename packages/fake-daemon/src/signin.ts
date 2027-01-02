// The fake master's sign-in at the account server: signin.start answers a device code, which the fake approves by itself after a few
// seconds, as a person would on the account server's page, and a browser sign-in's code at once; signin.status with wait_s answers once that moves. Signed in, pairing links
// carry the relay (pairing.ts).
import { Later } from '#src/conn.ts';
import { invalidParams, refused } from '#src/errors.ts';
import type { Pending as Warning } from '#src/taskcomments.ts';

/** How long the fake's person takes to approve the device code. */
export const APPROVE_MS = 3000;
const CODE_TTL_MS = 15 * 60_000;
export const EMAIL = 'owner@example.com';

type Pending = { user_code: string; verify_url: string; expires_at: string };

type Refusal = { reason: 'ended' | 'suspended'; since: string };

export class FakeSignIn {
  /** The main computer holds a key the account server was once given: signed in, or refused since. */
  signedIn = false;
  /** The account server no longer takes the key. A device code can wait over an ended one. */
  private refusal: Refusal | null = null;
  /** A sign-out the account server has not taken: it stays, as against a server that never answers. */
  private signingOut = false;
  /** Told when signedIn or the refusal moves: the owner's People row carries the main's account, and Requests the warning. */
  onChange: () => void = () => {};
  private pending: Pending | null = null;
  private approval: ReturnType<typeof setTimeout> | null = null;
  private waiters: (() => void)[] = [];
  private now: () => Date;

  constructor(now: () => Date) {
    this.now = now;
  }

  status() {
    const state = this.state();
    const known = this.signedIn || this.signingOut;
    return {
      signed_in: state === 'signed_in' || state === 'refused',
      state,
      reason: this.refusal?.reason ?? null,
      email: known ? EMAIL : null,
      provider: known ? 'google' : null,
      owner: this.signedIn,
      pending: this.pending,
      error: null,
    };
  }

  /** The account server stops taking the key: the sign-in reads refused for reason. */
  refuse(reason: Refusal['reason']): void {
    this.signingOut = false;
    const keyKept = true;
    this.set(keyKept, { reason, since: this.now().toISOString() });
  }

  /** A device code that waits until it is cancelled: no person of the fake approves it. Over a refused sign-in it stays refused beneath. */
  waitForPerson(): void {
    this.pending = this.code();
  }

  signOutStuck(): void {
    this.set(false);
    this.signingOut = true;
  }

  /** requests.view's warning of a refused sign-in, there until it is taken again or signed out. */
  warnings(): Warning[] {
    if (!this.refusal) return [];
    const { reason, since } = this.refusal;
    return [
      {
        task: null,
        title: reason === 'suspended' ? 'Handline account suspended' : 'Handline sign-in ended',
        kind: 'warning',
        source: 'machine',
        id: 'signin',
        agent: null,
        ask: null,
        warning: { kind: 'signin', reason, email: EMAIL },
        items: [],
        unread: 0,
        first_unread: null,
        last_at: since,
      },
    ];
  }

  private state() {
    if (this.signingOut) return 'signing_out';
    if (this.pending) return 'waiting';
    if (this.refusal) return 'refused';
    return this.signedIn ? 'signed_in' : 'signed_out';
  }

  call(method: string, p: Record<string, unknown>, accepted: () => unknown): unknown {
    switch (method) {
      case 'signin.status':
        return this.wait(p.wait_s);
      case 'signin.start':
        return this.start(p.code);
      case 'signin.cancel':
        if (!this.pending) return { accepted: false };
        this.set(this.signedIn, this.refusal);
        return { accepted: true };
      case 'signin.out':
        if (!this.signingOut) this.set(false);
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
    const redeemed = typeof code === 'string' && code !== '';
    const state = this.state();
    if (!redeemed && (state === 'signed_in' || state === 'waiting')) return this.status();
    if (this.refusal?.reason === 'suspended') throw refused({ gate: 'signin', reason: 'suspended: this Handline account is suspended' });
    if (this.signingOut) throw refused({ gate: 'signin', reason: 'signing_out: the last sign-out has not reached the account server yet' });
    if (redeemed) {
      this.set(true);
      return this.status();
    }
    this.pending = this.code();
    this.approval = setTimeout(() => this.set(true), APPROVE_MS);
    return this.status();
  }

  private code(): Pending {
    return {
      user_code: 'FECQ-UKDE',
      verify_url: 'https://accounts.example.com/device?code=FECQ-UKDE',
      expires_at: new Date(this.now().getTime() + CODE_TTL_MS).toISOString(),
    };
  }

  private set(signedIn: boolean, refusal: Refusal | null = null): void {
    if (this.approval) clearTimeout(this.approval);
    this.approval = null;
    this.pending = null;
    const moved = this.signedIn !== signedIn || this.refusal !== refusal;
    this.signedIn = signedIn;
    this.refusal = refusal;
    if (moved) this.onChange();
    const w = this.waiters;
    this.waiters = [];
    for (const f of w) f();
  }
}
