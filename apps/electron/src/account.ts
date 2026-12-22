import type { ShellApi, ShellCluster } from '@handline/app-core/shared';
import { beginBrowserSignIn, BrowserSignInCancelled, type BrowserSignIn, type BrowserSignInWait } from '#src/browser-signin.ts';
import type { SettingsFile } from '#src/mode.ts';

export type AccountSession = Awaited<ReturnType<NonNullable<ShellApi['accountSession']>>>;
export type AccountTeam = Awaited<ReturnType<NonNullable<ShellApi['accountOpenTeam']>>>;
type AccountFailure = Extract<AccountSession, { ok: false }>;
type SignOut = Awaited<ReturnType<NonNullable<ShellApi['accountSignOut']>>>;

export interface AccountCommands {
  session(): Promise<AccountSession>;
  signIn(): Promise<AccountSession>;
  open(id?: string): Promise<AccountTeam>;
  signOut(): Promise<SignOut>;
}

interface AccountOptions {
  file: Pick<SettingsFile, 'read' | 'write'>;
  session: AccountCommands['session'];
  redeem: (code: string, verifier: string) => Promise<AccountSession>;
  browser: (wait: BrowserSignInWait) => Promise<BrowserSignIn>;
  open: AccountCommands['open'];
  signOut: AccountCommands['signOut'];
  listed: () => ShellCluster[];
  adopt: (id: string) => Promise<unknown>;
}

const unavailable = (): AccountFailure => ({ ok: false, code: 'unavailable' });
const RETRY_MS = 5_000;

/** The pending joins belong to the app process and settings, so a renderer reload cannot lose them. */
export class AppAccount implements AccountCommands {
  private queue: Promise<unknown> = Promise.resolve();
  private signingIn: Promise<AccountSession> | null = null;
  private opening = new Map<string | undefined, Promise<AccountTeam>>();
  private timer: ReturnType<typeof setTimeout> | undefined;
  private readonly opts: AccountOptions;

  constructor(opts: AccountOptions) {
    this.opts = opts;
  }

  session(): Promise<AccountSession> {
    return this.serial(() => this.readSession());
  }

  private async readSession(): Promise<AccountSession> {
    const result = await this.opts.session();
    if (result.ok && !result.account) this.clearPending();
    return result;
  }

  signIn(): Promise<AccountSession> {
    return (this.signingIn ??= this.startSignIn().finally(() => (this.signingIn = null)));
  }

  private async startSignIn(): Promise<AccountSession> {
    let wait: BrowserSignInWait;
    try {
      wait = beginBrowserSignIn();
    } catch {
      return { ok: false, code: 'signin_failed' };
    }
    return this.serial(() => this.signInNow(wait)).finally(wait.done);
  }

  private async signInNow(wait: BrowserSignInWait): Promise<AccountSession> {
    if (wait.signal.aborted) return { ok: false, code: 'cancelled' };
    const current = await this.readSession().catch(unavailable);
    if (wait.signal.aborted) return { ok: false, code: 'cancelled' };
    if (!current.ok || current.account) return current;
    let browser: BrowserSignIn;
    try {
      browser = await this.opts.browser(wait);
    } catch (error) {
      return { ok: false, code: error instanceof BrowserSignInCancelled ? 'cancelled' : 'signin_failed' };
    }
    const result = await this.opts.redeem(browser.code, browser.verifier).catch(unavailable);
    browser.finish(result.ok && result.account !== null);
    return result;
  }

  open(id?: string): Promise<AccountTeam> {
    const running = this.opening.get(id);
    if (running) return running;
    const opened = this.serial(() => this.openNow(id)).finally(() => this.opening.delete(id));
    this.opening.set(id, opened);
    return opened;
  }

  private async openNow(id?: string): Promise<AccountTeam> {
    if (id === undefined) {
      const session = await this.readSession();
      if (!session.ok) return session;
      if (!session.account) return { ok: false, code: 'signed_out' };
      id = session.account.clusters[0]?.id;
      if (!id) return { ok: false, code: 'no_team' };
    }
    this.keep(id, { pending: true });
    this.resume();
    const result = await this.opts.open(id);
    if (!result.ok) {
      if (result.code !== 'unavailable') this.keep(id, { pending: false });
      return result;
    }
    if (result.status === 'offline') return result;
    const live = this.opts.listed().find((cluster) => cluster.id === result.id);
    if (result.id && !live) await this.opts.adopt(result.id);
    this.keep(id, { pending: false });
    if (live) return { ...result, status: live.reachable ? 'already_joined' : 'offline' };
    return result;
  }

  signOut(): Promise<SignOut> {
    return this.serial(async () => {
      const result = await this.opts.signOut();
      if (result.ok) this.clearPending();
      return result;
    });
  }

  /** Resumes joins on launch or after the last offline reply, without needing an open window. */
  resume(): void {
    if (this.timer || !this.opts.file.read().pendingAccountTeams?.length) return;
    this.timer = setTimeout(() => void this.retryPending(), RETRY_MS).unref();
  }

  private async retryPending(): Promise<void> {
    try {
      for (const id of this.opts.file.read().pendingAccountTeams ?? []) {
        await this.serial(async () => {
          if (this.opts.file.read().pendingAccountTeams?.includes(id)) await this.openNow(id);
        });
      }
    } finally {
      this.timer = undefined;
      this.resume();
    }
  }

  private clearPending(): void {
    const settings = this.opts.file.read();
    if (settings.pendingAccountTeams?.length) this.opts.file.write({ ...settings, pendingAccountTeams: [] });
  }

  private keep(id: string, { pending }: { pending: boolean }): void {
    const settings = this.opts.file.read();
    const kept = settings.pendingAccountTeams ?? [];
    if (pending === kept.includes(id)) return;
    this.opts.file.write({ ...settings, pendingAccountTeams: pending ? [...kept, id] : kept.filter((team) => team !== id) });
  }

  private serial<T>(run: () => Promise<T>): Promise<T | AccountFailure> {
    const done = this.queue.then(run).catch(unavailable);
    this.queue = done;
    return done;
  }
}
