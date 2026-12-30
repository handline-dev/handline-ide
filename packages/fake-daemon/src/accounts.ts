// The fake daemon's accounts: gauges, who is on each, and the settings the page edits, on the accounts topic.
import type { Account, Methods, Person, Timestamp } from '@handline/contract';
import { Failure, invalidParams, orSettled, orSettledGone, settled } from '#src/errors.ts';
import { usageRows } from '#src/account-usage.ts';
import { OWNER } from '#src/names.ts';
import { loginMove, loginPage } from '#src/login-page.ts';
import { FakePlacement } from '#src/placement.ts';
import { FIVE_S, paceOf, weekPatch, withOutlook, withWeekOutlook } from '#src/pace-outlook.ts';
import { RUNNER_NODE, SELF_NODE, weekRunsOutAt } from '#src/usage.ts';

/** The code a test daemon's login takes as right; any other ends the login failed. */
export const GOOD_LOGIN_CODE = 'good-code';
export const VENDORS = ['claude', 'opencode', 'codex'];

/** A name account.add and account.adopt take: absent, or one plain line with no slash, not starting with a dot. */
function checkName(name: unknown): void {
  if (name != null && (typeof name !== 'string' || !name || name.includes('/') || name.startsWith('.')))
    throw invalidParams('bad account name', 'account');
}

/** A tool and its login found on this Mac outside Handline (accounts.discover). */
export type FoundLogin = Methods['accounts.discover']['result']['found'][number];

/** What the accounts need of the daemon that hosts them: to emit on their topic, and the agents' fixtures. */
interface Host {
  emit(topic: 'accounts', type: string, f: { title?: string; data: Record<string, unknown> }): void;
  sessions: Map<string, { fx: { name: string; account: string | null; state: string } }>;
  people: { list(): { people: Person[] } };
}
const HOUR = 3_600_000;
export class FakeAccounts {
  private rows: Account[] = [];
  /** Each person's account_split, which asks them at their second account. */
  readonly placement = new FakePlacement(() => this.now());
  /** The monthly fee set on an account (setting.set plan_fee); none: its plan's. */
  private fees = new Map<string, number>();
  private host: Host;
  private now: () => Timestamp;
  private on: boolean;

  /** Told an account just added, or whose login moved. */
  moved: (a: Account) => void = () => {};
  /** Told an account was removed. */
  removed: (name: string) => void = () => {};

  /** `on` false is a daemon that does not serve accounts: it lists none of their methods. */
  constructor(host: Host, now: () => Timestamp, on: boolean) {
    this.host = host;
    this.now = now;
    this.on = on;
    if (on) this.seed();
  }

  /** Whether the daemon lists this method. */
  lists = (name: string): boolean => this.on || !/^accounts?\./.test(name);

  private emit(a: Account) {
    // The topic row is the one without the usage fields, as the daemon sends it.
    const {
      plan: _p,
      assignable: _a,
      assign_reason: _r,
      not_picked: _np,
      agents_assigned: _n,
      agents_running: _g,
      agents_background: _b,
      ...row
    } = a;
    this.host.emit('accounts', 'account.changed', { title: a.label, data: row });
  }
  /** The daemon's usage look finding the account's usage moved: account.changed carries the row with the usage and roster fields, as
   * accounts.list {usage, roster} shows it, without the email every role would see. */
  usageMoved(name: string, patch: Partial<Account>): void {
    const r = this.find(name);
    Object.assign(r, weekPatch(r.weekly, patch, this.now()));
    const { email: _e, ...row } = this.view(r);
    this.host.emit('accounts', 'account.changed', { title: r.label, data: row });
  }
  private agentsOn(account: string): string[] {
    return [...this.host.sessions.values()].filter((s) => s.fx.account === account).map((s) => s.fx.name);
  }

  /** Takes every account off the roster: a Mac that has none yet. */
  reset(): void {
    this.rows = [];
    this.kept.clear();
    this.unused.clear();
  }

  /** Adds an account; its `agents` are read from the sessions when listed. */
  add(a: Partial<Account> & { name: string }): Account {
    const row: Account = {
      login_state: 'ok',
      login: null,
      five_hour: null,
      weekly: null,
      agents: [],
      machines: [],
      moves: [],
      label: a.name,
      vendor: 'claude',
      recover: false,
      paused: false,
      cycle: { on: false, end: null, end_is_default: true },
      ...a,
    };
    // A week seeded as reset early is paced from then.
    this.rows.push(Object.assign(row, a.weekly?.started_at ? weekPatch(null, a, this.now()) : {}));
    return row;
  }

  /** Seeds the three accounts the sessions' fixtures mention, in the states a page has to draw: alpha ahead of its pace line, beta behind it, gamma over it. */
  private seed(): void {
    const now = Date.parse(this.now());
    const at = (h: number): Timestamp => new Date(now + h * HOUR).toISOString();
    this.add({
      name: 'alpha',
      email: 'alpha@example.com',
      five_hour: { used_pct: 41, resets_at: at(2.2), source: 'measured' },
      weekly: { used_pct: 62, resets_at: at(70), source: 'measured' },
      pace: paceOf(62, 70),
      label: 'alpha',
      plan: 'Pro',
      assignable: true,
      assign_reason: '',
      not_picked: null,
    });
    this.add({
      name: 'beta',
      label: 'review',
      email: 'review.team@example.com',
      five_hour: { used_pct: 88, resets_at: at(1), source: 'measured' },
      weekly: { used_pct: 30, resets_at: at(100), source: 'estimated' },
      pace: paceOf(30, 100),
      cycle: { on: true, end: '2026-10-28', end_is_default: false },
      machines: [RUNNER_NODE],
      plan: 'Pro',
      assignable: false,
      assign_reason: '5h 88% at last reading',
      not_picked: { kind: 'other', text: '5h 88% at last reading' },
    });
    // gamma's pace is its last weekly reading, kept until the week resets though the login has lapsed: it is far over the line.
    this.add({
      name: 'gamma',
      label: 'side',
      login_state: 'needs_login',
      email: 'gamma.work@example.com',
      five_hour: null,
      weekly: null,
      pace: paceOf(97, 50),
      not_picked: { kind: 'login', text: 'not logged in' },
    });
  }

  /** By account, the member it is kept for: only they log it in, and removing them removes it. */
  private kept = new Map<string, string>();

  /** The person an account is kept for: the member who added it, else the owner. */
  private holder(name: string): string {
    return this.kept.get(name) ?? OWNER;
  }

  /** Person.tools: the vendors of the logged-in accounts kept for person, sorted. */
  toolsOf(person: string): string[] {
    const vendors = this.rows.filter((r) => r.login_state === 'ok' && this.holder(r.name) === person).map((r) => r.vendor);
    return [...new Set(vendors)].sort();
  }

  /** A member's accounts call: they log in and remove only an account kept for them, one they add is kept for them, and they see the
   * email of their own accounts only. */
  memberCall(
    member: string,
    method: string,
    call: { p: Record<string, unknown>; accepted: (said: string, extra?: object) => unknown },
  ): unknown {
    const { p, accepted } = call;
    const verb = { 'account.login': 'log in', 'account.logout': 'log out', 'account.remove': 'remove' }[method];
    if (verb && this.kept.get(String(p.account)) !== member)
      throw new Failure('refused', `${String(p.account)} is another person's account: you can ${verb} only your own`, {
        reason: 'role',
        gate: 'role',
      });
    if (method === 'accounts.list')
      return {
        accounts: usageRows(this.list().accounts, p).map(({ email, ...a }) =>
          this.kept.get(a.name) === member ? { ...a, email: email ?? null } : a,
        ),
      };
    const said = this.call(method, p, accepted);
    if (method === 'account.add') this.kept.set(this.rows[this.rows.length - 1].name, member);
    return method === 'account.add' ? { ...(said as object), placement_ask: this.asked(member) } : said;
  }

  /** One accounts method; `accepted` makes the reply of a write. */
  call(method: string, p: Record<string, unknown>, accepted: (said: string, extra?: object) => unknown): unknown {
    switch (method) {
      case 'accounts.list':
        return { accounts: usageRows(this.list().accounts, p) };
      case 'account.add':
        return this.register(p, accepted);
      case 'account.login':
        return this.startLogin(p, accepted);
      case 'account.login_code':
        this.giveCode(p);
        return accepted('Code sent.');
      case 'accounts.discover':
        return { found: this.found.map((f) => ({ ...f })) };
      case 'account.adopt':
        return this.adopt(p, accepted);
      case 'account.remove':
        return this.remove(p, accepted);
      case 'account.logout':
        return this.logout(p, accepted);
      case 'account.read_usage':
        this.readUsage(p);
        return accepted('Usage is read at the next tick.');
      default:
        throw new Failure('refused', `the fake daemon does not serve ${method}`, { reason: 'unsupported', gate: 'unsupported' });
    }
  }

  /** What action.cancel of a login does: the login ends cancelled, and an account never logged in that it was added for is removed. */
  cancelLoginOf(p: Record<string, unknown>, accepted: (said: string, extra?: object) => unknown): unknown {
    const removed = this.cancelLogin(p);
    return removed
      ? accepted('Cancelled; the account was never logged in, so it is removed.', { account_removed: removed })
      : accepted('Cancelled.');
  }

  planFee(name: string): number | null {
    return this.fees.get(name) ?? null;
  }

  /** stats.outlook reads only the Claude accounts listed, not every one it has figures for. */
  listedOnly = false;

  list(): { accounts: Account[] } {
    return { accounts: this.rows.map((r) => this.view(r)) };
  }

  set(p: Record<string, unknown>): void {
    const r = this.find(p.account);
    if (typeof p.label === 'string') r.label = p.label.trim() || r.name;
    if (typeof p.recover === 'boolean') r.recover = p.recover;
    if (typeof p.paused === 'boolean') r.paused = p.paused;
    if (typeof p.cycle === 'boolean') r.cycle = { ...r.cycle, on: p.cycle };
    // A last day turns the month cycle on, and taking it away turns it off, as a cycle with no last day never ends.
    if (p.cycle_end !== undefined) {
      const end = (p.cycle_end as string | null) ?? null;
      r.cycle = { on: end !== null, end, end_is_default: end === null };
    }
    if (p.plan_fee !== undefined) {
      if (p.plan_fee === null) this.fees.delete(r.name);
      else this.fees.set(r.name, p.plan_fee as number);
    }
    this.emit(this.view(r));
  }

  /** `hl account add --no-login`: the account exists and needs a login. A used name is refused; a bad name or an unknown vendor is a bad param. */
  private register(p: Record<string, unknown>, accepted: (said: string, extra?: object) => unknown): unknown {
    checkName(p.account);
    if (p.vendor !== undefined && !VENDORS.includes(String(p.vendor))) throw invalidParams(`no driver for ${String(p.vendor)}`, 'vendor');
    const name = this.freeName(p.account);
    const vendor = p.vendor === undefined ? 'claude' : String(p.vendor);
    const added = this.add({ name, login_state: 'needs_login', vendor });
    this.unused.add(name);
    this.emit(this.view(added));
    this.moved(this.view(added));
    return accepted('Added.', { account: name, placement_ask: this.asked(OWNER) });
  }

  /** What accounts.discover finds: a logged-in Claude and Codex at home. A test sets it to show other cases. */
  found: FoundLogin[] = [
    { vendor: 'claude', source: '~/.claude', installed: true, logged_in: true, adoptable: false },
    { vendor: 'codex', source: '~/.codex', installed: true, logged_in: true, adoptable: true },
  ];

  /** account.adopt: a codex account sharing a found codex login, logged in at once. */
  private adopt(p: Record<string, unknown>, accepted: (said: string, extra?: object) => unknown): unknown {
    if (p.vendor !== 'codex') throw invalidParams('only a codex login can be shared; add the account and log in', 'vendor');
    checkName(p.account);
    const f = this.found.find((x) => x.vendor === 'codex' && x.source === p.source);
    if (!f) throw new Failure('not_found', `no codex login at ${String(p.source)}`, { what: 'source' });
    if (f.logged_in !== true) throw new Failure('refused', `${f.source} is not logged in`, { reason: 'not_logged_in', gate: 'state' });
    const name = this.freeName(p.account);
    const added = this.add({ name, login_state: 'ok', vendor: 'codex' });
    this.emit(this.view(added));
    this.moved(this.view(added));
    return accepted('Added, using the login in ' + f.source + '.', { account: name });
  }

  /** The name given (checked by checkName), or account<n> when absent, n one past the accounts there are, moving on past a name in use;
   * a given name in use is refused. */
  private freeName(given: unknown): string {
    let name = given as string | null | undefined;
    if (name == null) {
      let n = this.rows.length + 1;
      while (this.rows.some((x) => x.name === `account${n}`)) n++;
      name = `account${n}`;
    }
    if (this.rows.some((x) => x.name === name))
      throw new Failure('refused', `account '${name}' already exists`, { reason: 'exists', gate: 'state' });
    return name;
  }

  /** A codex login ends done this long after it starts, as the CLI exits once the person typed the code. */
  deviceLoginMs = 3000;

  private logins = new Map<string, Account>();
  /** Accounts account.add made with no login of theirs done since: cancelling a login of one removes it. */
  private unused = new Set<string>();
  private loginSeq = 0;

  /** A login runs without a terminal: the reply holds the URL, and the code comes back through `giveCode`. One at a time per account. */
  private startLogin(p: Record<string, unknown>, accepted: (said: string, extra?: object) => unknown): unknown {
    const r = this.find(p.account);
    if (r.login && (r.login.state === 'waiting' || r.login.state === 'code_sent'))
      throw new Failure('refused', `${r.name} is already logging in`, { reason: 'logging_in', gate: 'state' });
    const machine = typeof p.machine === 'string' && p.machine !== SELF_NODE ? p.machine : undefined;
    if (machine !== undefined && machine !== RUNNER_NODE)
      throw new Failure('refused', `${machine} is offline: log in there once it is back`, { reason: 'offline', gate: 'state' });
    const login_id = `login-${++this.loginSeq}`;
    this.logins.set(login_id, r);
    this.setLogin({ r, login_id, state: 'waiting', machine });
    if (r.vendor === 'codex') {
      // The device flow: the person types the code at the page, and the CLI exits logged in; nothing comes back through the app.
      const end = () =>
        this.rows.includes(r) &&
        r.login?.login_id === login_id &&
        r.login.state === 'waiting' &&
        this.setLogin({ r, login_id, state: 'done' });
      setTimeout(end, this.deviceLoginMs).unref();
    }
    const page = loginPage({ vendor: r.vendor, login_id, remote: machine !== undefined });
    return accepted('Login started.', { login_id, state: 'waiting', ...page, action: r.last_action });
  }

  private setLogin({
    r,
    login_id,
    state,
    reason,
    machine = r.login?.login_id === login_id ? r.login.machine : undefined,
  }: {
    r: Account;
    login_id: string;
    state: NonNullable<Account['login']>['state'];
    reason?: string;
    machine?: string;
  }): void {
    Object.assign(r, loginMove(r, { login_id, state, ...(machine ? { machine } : {}), ...(reason ? { reason } : {}) }));
    if (state === 'done') this.unused.delete(r.name);
    if (state === 'done' && !machine) r.login_state = 'ok';
    if (state === 'done' && machine && !r.machines.includes(machine)) r.machines.push(machine);
    this.emit(this.view(r));
    this.moved(this.view(r));
  }
  private login(id: unknown): Account {
    const r = this.logins.get(String(id));
    if (!r || r.login?.login_id !== id) throw new Failure('not_found', `no such login: ${String(id)}`, { what: 'login' });
    return r;
  }

  /** The code goes to a login that waits for it; the login ends at once, done for the right code and failed with a reason for any other. */
  private giveCode(p: Record<string, unknown>): void {
    // The code 'ended-code' finds the login gone, as the daemon answers once it ran out its time or restarted.
    if (p.code === 'ended-code') this.logins.get(String(p.login_id))!.login = null;
    const r = orSettled({ outcome: 'ended', same: false }, () => this.login(p.login_id));
    if (!['waiting', 'code_sent'].includes(r.login!.state)) throw settled({ outcome: 'ended', same: false });
    if (typeof p.code !== 'string' || !p.code) throw invalidParams('a code is needed', 'code');
    if (r.login!.state !== 'waiting' || r.vendor === 'codex')
      throw new Failure('refused', 'the login is not waiting for a code', { reason: 'not_waiting', gate: 'state' });
    this.setLogin({ r, login_id: String(p.login_id), state: 'code_sent' });
    if (p.code === GOOD_LOGIN_CODE) this.setLogin({ r, login_id: String(p.login_id), state: 'done' });
    else this.setLogin({ r, login_id: String(p.login_id), state: 'failed', reason: 'the code was not accepted' });
  }

  /** Idempotent: a login that has ended stays as it ended. An account added and never logged in goes with it: its name is returned. */
  private cancelLogin(p: Record<string, unknown>): string | undefined {
    const r = orSettled({ outcome: 'ended', same: true }, () => this.login(p.login_id));
    if (r.login!.state === 'waiting' || r.login!.state === 'code_sent')
      this.setLogin({ r, login_id: String(p.login_id), state: 'cancelled' });
    if (!this.unused.delete(r.name)) return undefined;
    this.rows = this.rows.filter((x) => x !== r);
    this.kept.delete(r.name);
    this.removed(r.name);
    return r.name;
  }

  /** The sequence of `hl account remove`: refused while an agent is on the account; a dry run says so and changes nothing; else `confirm` is the name. */
  private remove(p: Record<string, unknown>, accepted: (said: string, extra?: object) => unknown): unknown {
    const r = orSettledGone('account', p.account, () => this.find(p.account));
    const on = this.agentsOn(r.name);
    const plan = on.length
      ? [`refused: ${on.join(', ')} still on ${r.name}`]
      : [`log ${r.name} out`, `move its directory aside`, `take ${r.name} off the roster`];
    if (p.dry_run) return accepted('Dry run.', { would_remove: !on.length, plan });
    if (on.length) throw new Failure('refused', plan[0], { reason: 'agents_on_account', gate: 'state' });
    if (p.confirm !== r.name) throw new Failure('bad_request', `confirm must be the account's name, ${r.name}`);
    this.rows = this.rows.filter((x) => x !== r);
    this.unused.delete(r.name);
    this.kept.delete(r.name);
    this.removed(r.name);
    return accepted('Removed.');
  }

  /** One machine's logout: the account and its other machines stay. The fake's sessions all run here, so only this machine's is refused
   * while an agent is on the account. */
  private logout(p: Record<string, unknown>, accepted: (said: string, extra?: object) => unknown): unknown {
    const r = this.find(p.account);
    const machine = typeof p.machine === 'string' && p.machine !== SELF_NODE ? p.machine : undefined;
    const here = machine === undefined;
    if (here ? r.login_state !== 'ok' : !r.machines.includes(machine))
      throw new Failure('refused', `${r.name} is not logged in there`, { reason: 'not_logged_in', gate: 'state' });
    const on = here && p.stop_agents !== true ? this.agentsOn(r.name) : [];
    if (on.length)
      throw new Failure('refused', `${r.name} has a session open there for ${on.join(', ')}`, {
        reason: 'agents_on_account',
        gate: 'state',
      });
    if (here) r.login_state = 'needs_login';
    else r.machines = r.machines.filter((m) => m !== machine);
    this.emit(this.view(r));
    return accepted(`Logged ${r.name} out.`);
  }

  /** person.remove: the accounts kept for the person are logged out and gone. */
  removeOf(person: string): void {
    this.rows = this.rows.filter((r) => this.kept.get(r.name) !== person);
    for (const [name, who] of this.kept) if (who === person) this.kept.delete(name);
  }

  /** Seeds a stall on an account, as a turn there ending on an error the account itself caused would. */
  stall(name: string, why: { reason: string; error?: string; detail?: string }): void {
    const r = this.find(name);
    r.stalled = { reason: why.reason, error: why.error ?? why.reason, detail: why.detail ?? '', since: this.now() };
    this.emit(this.view(r));
  }

  /** The fake has no reading to refresh: it refuses as the daemon does, an account not logged in or STALLED. */
  private readUsage(p: Record<string, unknown>): void {
    const r = this.find(p.account);
    if (r.login_state !== 'ok' || r.stalled)
      throw new Failure('refused', `${r.name}: not logged in, or STALLED`, { reason: 'not_usable', gate: 'state' });
  }

  loggedIn(name: string): void {
    const r = this.find(name);
    r.login_state = 'ok';
    this.emit(this.view(r));
  }

  /** Whether person is to be asked about account_split now (Account.placement_ask). */
  private asked = (person: string) => this.placement.ask(person, this.rows.filter((r) => this.holder(r.name) === person).length);

  private view(r: Account): Account {
    const agents = this.agentsOn(r.name);
    const running = [...this.host.sessions.values()].filter((s) => s.fx.account === r.name && ['running', 'waiting'].includes(s.fx.state));
    const now = Date.parse(this.now());
    const holder = this.host.people.list().people.find((p) => p.key === this.holder(r.name));
    return {
      ...r,
      person: holder ? { key: holder.key, display_name: holder.display_name } : null,
      placement_ask: holder ? this.asked(holder.key) : false,
      five_hour: withOutlook(r.five_hour, FIVE_S, now),
      weekly: withWeekOutlook(r.weekly, weekRunsOutAt(r.name, now), now),
      agents,
      // The runners it is logged in on are kept; this machine's own login is its login_state.
      machines: [...(r.login_state === 'ok' ? [SELF_NODE] : []), ...r.machines],
      // A paused account takes no new agent.
      ...(r.paused
        ? {
            assignable: false,
            not_picked: { kind: 'paused', text: `paused - not picked; resume it in the app's settings for ${r.name}` },
          }
        : {}),
      agents_assigned: r.agents_assigned ?? agents.length,
      agents_running: r.agents_running ?? running.length,
      agents_background: r.agents_background ?? 0,
      cycle: { ...r.cycle },
    };
  }
  private find(name: unknown): Account {
    const r = this.rows.find((x) => x.name === name);
    if (!r) throw new Failure('not_found', `no account ${String(name)}`, { what: 'account' });
    return r;
  }
}
