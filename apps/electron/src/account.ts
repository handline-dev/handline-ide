import type { ShellApi, ShellCluster } from '@handline/app-core/shared';
import { beginBrowserSignIn, BrowserSignInCancelled, type BrowserSignIn, type BrowserSignInWait } from '#src/browser-signin.ts';
import type { SettingsFile } from '#src/mode.ts';

export type AccountSession = Awaited<ReturnType<NonNullable<ShellApi['accountSession']>>>;
export type AccountTeam = Awaited<ReturnType<NonNullable<ShellApi['accountOpenTeam']>>>;
export type AccountApproval = Omit<Extract<AccountTeam, { status: 'approval' }>, 'ok' | 'status' | 'id'>;
type AccountFailure = Extract<AccountSession, { ok: false }>;
type SignOut = Awaited<ReturnType<NonNullable<ShellApi['accountSignOut']>>>;

export interface AccountCommands {
  session(): Promise<AccountSession>;
  signIn(): Promise<AccountSession>;
  cancelSignIn(): Promise<{ ok: true }>;
  open(id?: string): Promise<AccountTeam>;
  waitForApproval(): Promise<AccountTeam>;
  cancelApproval(): Promise<SignOut>;
  signOut(): Promise<SignOut>;
}

interface AccountOptions {
  file: Pick<SettingsFile, 'read' | 'write'>;
  session: AccountCommands['session'];
  redeem: (code: string, verifier: string) => Promise<AccountSession>;
  browser: (wait: BrowserSignInWait) => Promise<BrowserSignIn>;
  open: AccountCommands['open'];
  begin?: (ask: { id: string; owner: boolean; show: (approval: AccountApproval) => void; signal: AbortSignal }) => Promise<AccountTeam>;
  signOut: AccountCommands['signOut'];
  listed: () => ShellCluster[];
  adopt: (id: string) => Promise<unknown>;
}

const unavailable = (): AccountFailure => ({ ok: false, code: 'unavailable' });
const RETRY_MS = 5_000;
const cancelled = (): AccountFailure => ({ ok: false, code: 'cancelled' });

interface PendingApproval {
  id: string;
  abort: AbortController;
  first: Promise<AccountTeam>;
  result: Promise<AccountTeam>;
  ended: boolean;
}

/** The pending joins belong to the app process and settings, so a renderer reload cannot lose them. */
export class AppAccount implements AccountCommands {
  private queue: Promise<unknown> = Promise.resolve();
  private signingIn: Promise<AccountSession> | null = null;
  private signInWait?: BrowserSignInWait;
  private opening = new Map<string | undefined, Promise<AccountTeam>>();
  private openGeneration = 0;
  private approval?: PendingApproval;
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

  async cancelSignIn(): Promise<{ ok: true }> {
    this.signInWait?.cancel();
    return { ok: true };
  }

  private async startSignIn(): Promise<AccountSession> {
    let wait: BrowserSignInWait;
    try {
      wait = beginBrowserSignIn();
    } catch {
      return { ok: false, code: 'signin_failed' };
    }
    this.signInWait = wait;
    return this.serial(() => this.signInNow(wait)).finally(() => {
      wait.done();
      this.signInWait = undefined;
    });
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
    const generation = this.openGeneration;
    const opened = this.serial(() => this.openNow(id, { generation })).finally(() => {
      if (this.opening.get(id) === opened) this.opening.delete(id);
    });
    this.opening.set(id, opened);
    return opened;
  }

  private async openNow(id?: string, { generation }: { generation?: number } = {}): Promise<AccountTeam> {
    let owner = false;
    const stopped = () => generation !== undefined && generation !== this.openGeneration;
    if (stopped()) return cancelled();
    const begin = generation !== undefined ? this.opts.begin : undefined;
    if (id === undefined || begin) {
      const session = await this.readSession();
      if (stopped()) return cancelled();
      if (!session.ok) return session;
      if (!session.account) return { ok: false, code: 'signed_out' };
      // With no team named, a team the account was invited to comes before its own: an invite must not open the person's own empty team.
      id ??= (session.account.clusters.find((cluster) => !cluster.owner) ?? session.account.clusters[0])?.id;
      if (begin) {
        const team = session.account.clusters.find((cluster) => cluster.id === id);
        owner = team?.owner ?? false;
      }
      if (!id) return { ok: false, code: 'no_team' };
    }
    if (this.approval && !this.approval.ended) {
      return this.approval.id === id ? this.approval.first : { ok: false, code: 'approval_required' };
    }
    if (begin) return this.beginApproval(id, owner, begin);
    this.keep(id, { pending: true });
    this.resume();
    const result = await this.opts.open(id);
    return this.finishOpen(id, result);
  }

  private beginApproval(id: string, owner: boolean, begin: NonNullable<AccountOptions['begin']>): Promise<AccountTeam> {
    if (!owner) {
      this.keep(id, { pending: true });
      this.resume();
    }
    const abort = new AbortController();
    let publish!: (value: AccountTeam) => void;
    const first = new Promise<AccountTeam>((resolve) => (publish = resolve));
    let shown = false;
    const result = begin({
      id,
      owner,
      show: (approval) => {
        shown = true;
        this.keep(id, { pending: false });
        publish({ ok: true, status: 'approval', id, ...approval });
      },
      signal: abort.signal,
    })
      .then((value) => this.finishOpen(id, value, !owner && !shown))
      .catch(unavailable)
      .then((value) => {
        if (this.approval?.abort === abort) this.approval.ended = true;
        const joined = value.ok && (value.status === 'ready' || value.status === 'already_joined');
        const ended = abort.signal.aborted && !joined ? cancelled() : value;
        publish(ended);
        return ended;
      });
    this.approval = { id, abort, first, result, ended: false };
    return first;
  }

  private async finishOpen(id: string, result: AccountTeam, retry = true): Promise<AccountTeam> {
    if (!result.ok) {
      if (!retry || result.code !== 'unavailable') this.keep(id, { pending: false });
      return result;
    }
    if (result.status === 'offline' || result.status === 'approval') return result;
    const live = this.opts.listed().find((cluster) => cluster.id === result.id);
    if (result.id && !live) await this.opts.adopt(result.id);
    this.keep(id, { pending: false });
    if (live) return { ...result, status: live.reachable ? 'already_joined' : 'offline' };
    return result;
  }

  waitForApproval(): Promise<AccountTeam> {
    return this.approval?.result ?? Promise.resolve(cancelled());
  }

  async cancelApproval(): Promise<SignOut> {
    this.openGeneration++;
    this.opening.clear();
    const approval = this.approval;
    if (approval && !approval.ended) {
      this.keep(approval.id, { pending: false });
      approval.abort.abort();
      await approval.result;
    }
    return { ok: true };
  }

  async signOut(): Promise<SignOut> {
    await this.cancelApproval();
    return this.serial(async () => {
      await this.cancelApproval();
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
