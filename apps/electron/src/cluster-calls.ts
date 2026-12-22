import type { Fail, ShellCluster } from '@handline/app-core/shared';
import { bad, fromWindow, type Reply, type Sender } from '#src/bridge.ts';
import { browserSignInCancel, BrowserSignInCancelled, type BrowserCode, type BrowserSignIn } from '#src/browser-signin.ts';
import { clusterFailure, clusterMessages } from '#src/cluster-failure.ts';
import type { OfferInput } from '#src/mode.ts';

export interface ClusterDeps {
  list(): ShellCluster[];
  /** Joins the cluster the link names; rejects with a sentence when it cannot. */
  join(i: OfferInput): Promise<ShellCluster>;
  /** An invite link's sign-in: the email kept for it, else with a provider a new browser sign-in; '' with neither. */
  signIn(link: string, provider?: 'google' | 'github'): Promise<string>;
  /** A browser sign-in at the own master's account server with `provider`: the one-time code it comes back with. */
  browserCode(provider: 'google' | 'github'): Promise<BrowserSignIn>;
  /** Drops an invite this Mac signed in for but did not join: the sign-in kept for it goes. */
  decline(link: string): Promise<void>;
  /** Leaves that cluster; rejects with a sentence when it cannot. */
  leave(id: string): Promise<void>;
  /** Makes this Mac that cluster's master (node.promote on its engine); rejects with the engine's reason when it cannot. */
  promote(id: string): Promise<Promoted>;
}

type Promoted = { number: number; handed_over: boolean };
/** How long a browser sign-in's code waits for browserDone; its browser itself stops waiting sooner (browser-signin.ts). */
const REDEEM_MS = 5 * 60_000;
const isId = (v: unknown): v is string => typeof v === 'string' && /^[0-9a-f]{8}$/.test(v);

const OFFER_KEYS = ['link', 'address', 'code', 'name'];
const MAX_OFFER = 2048;

/** The clusters this Mac joined (clusters.ts): the list with each one's master and device token, join and leave, from the window only. */
export class ClusterCalls {
  private origin: string;
  private d: ClusterDeps;
  /** The browser sign-ins whose code the page redeems now, by code: each one's browser waits for browserDone. */
  private redeeming = new Map<string, (ok: boolean) => void>();
  constructor(origin: string, d: ClusterDeps) {
    this.origin = origin;
    this.d = d;
  }
  list(e: Sender): { ok: true; clusters: ShellCluster[] } | Fail<'bad_request'> {
    return fromWindow(e, this.origin) ? { ok: true, clusters: this.d.list() } : bad('not from the app window');
  }
  async join(e: Sender, arg: unknown): Promise<({ ok: true } & ShellCluster) | Fail<'bad_request' | 'cannot_join'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    const o = arg as Record<string, unknown> | null;
    const okShape =
      typeof o === 'object' &&
      o !== null &&
      !Array.isArray(o) &&
      Object.entries(o).every(([k, v]) => OFFER_KEYS.includes(k) && typeof v === 'string' && v.length <= MAX_OFFER);
    if (!okShape) return bad('joinCluster takes { link, name? } or { address, code }');
    try {
      return { ok: true, ...(await this.d.join(o)) };
    } catch (err) {
      return { ok: false, code: 'cannot_join', message: clusterFailure(err, clusterMessages.join) };
    }
  }
  async signIn(e: Sender, arg: unknown): Promise<{ ok: true; email: string } | Fail<'bad_request' | 'cannot_sign_in' | 'cancelled'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    const o = (typeof arg === 'object' && arg !== null ? arg : {}) as Record<string, unknown>;
    const { link, provider } = o;
    if (typeof link !== 'string' || link.length > MAX_OFFER || (provider !== undefined && provider !== 'google' && provider !== 'github'))
      return bad("inviteSignIn takes { link, provider?: 'google' | 'github' }");
    try {
      return { ok: true, email: await this.d.signIn(link, provider) };
    } catch (err) {
      if (err instanceof BrowserSignInCancelled) return { ok: false, code: 'cancelled', message: 'Not signed in' };
      return { ok: false, code: 'cannot_sign_in', message: clusterFailure(err, clusterMessages.signIn) };
    }
  }
  async browserCode(e: Sender, arg: unknown): Promise<({ ok: true } & BrowserCode) | Fail<'bad_request' | 'cannot_sign_in' | 'cancelled'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (arg !== 'google' && arg !== 'github') return bad("browserSignIn takes 'google' or 'github'");
    try {
      const { code, verifier, finish } = await this.d.browserCode(arg);
      this.redeeming.set(code, finish);
      setTimeout(() => this.redeeming.delete(code), REDEEM_MS).unref();
      return { ok: true, code, verifier };
    } catch (err) {
      if (err instanceof BrowserSignInCancelled) return { ok: false, code: 'cancelled', message: 'Not signed in' };
      return { ok: false, code: 'cannot_sign_in', message: clusterFailure(err, clusterMessages.signIn) };
    }
  }
  browserCancel(e: Sender): Reply | Fail<'bad_request'> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    browserSignInCancel();
    return { ok: true };
  }
  /** The page redeemed a browser sign-in's code: its browser is shown the Signed in page when that signed in, else the error page. */
  browserDone(e: Sender, arg: unknown): Reply | Fail<'bad_request'> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    const o = (typeof arg === 'object' && arg !== null ? arg : {}) as Record<string, unknown>;
    const finish = typeof o.code === 'string' ? this.redeeming.get(o.code) : undefined;
    if (!finish || typeof o.ok !== 'boolean') return bad('browserSignInDone takes { code, ok } of a browser sign-in');
    this.redeeming.delete(o.code as string);
    finish(o.ok);
    return { ok: true };
  }
  async decline(e: Sender, arg: unknown): Promise<Reply | Fail<'cannot_decline'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (typeof arg !== 'string' || arg.length > MAX_OFFER) return bad('inviteDecline takes an invite link');
    try {
      await this.d.decline(arg);
      return { ok: true };
    } catch (err) {
      return { ok: false, code: 'cannot_decline', message: clusterFailure(err, clusterMessages.decline) };
    }
  }
  async leave(e: Sender, arg: unknown): Promise<Reply | Fail<'cannot_leave'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (!isId(arg) && arg !== '') return bad("leaveCluster takes a cluster id, or '' for this Mac's own");
    try {
      await this.d.leave(arg);
      return { ok: true };
    } catch (err) {
      return { ok: false, code: 'cannot_leave', message: clusterFailure(err, clusterMessages.leave) };
    }
  }
  async promote(e: Sender, arg: unknown): Promise<({ ok: true } & Promoted) | Fail<'bad_request' | 'cannot_promote'>> {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (!isId(arg)) return bad('promoteCluster takes a cluster id');
    try {
      return { ok: true, ...(await this.d.promote(arg)) };
    } catch (err) {
      return { ok: false, code: 'cannot_promote', message: clusterFailure(err, clusterMessages.promote) };
    }
  }
}
