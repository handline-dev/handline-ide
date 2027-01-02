// A person's own GitHub (github.list, github.connect, github.disconnect): the device login ends by itself, connected as the caller.
import type { LastAction, Topic } from '@handline/contract';
import { DEVICE_CODE } from '#src/login-page.ts';
import { Failure, refused } from '#src/errors.ts';
import { SELF_NODE } from '#src/usage.ts';
import { nextActionId, type ActionSource, type Canceller } from '#src/actioncancel.ts';
import type { Pending as Warning } from '#src/taskcomments.ts';
import type { ModuleHost } from '#src/modules.ts';
import { OWNER } from '#src/names.ts';
import type { FakeSignIn } from '#src/signin.ts';

type Login = { login_id: string; state: 'waiting' | 'done' | 'failed' | 'cancelled'; machine: string; account?: string; reason?: string };
type Host = {
  emit(topic: Topic, type: string, f?: { data?: Record<string, unknown> }): void;
  admin: { nodeName(node: string): string; offline?(node: string): boolean };
};
/** A kept connection: `refused` is when GitHub stopped taking it; `disconnecting` is a disconnect its offline device has yet to hear. */
type Connection = { person: string; login: string; name: string; machine: string; refused?: string; disconnecting?: boolean };

/** The caller's GitHub connection as github.list's last_action tells it: running while the login waits, then how it ended. */
function connectionOf(l: Login, at: { id: number; started: number; ended?: number }): LastAction {
  const state = l.state === 'waiting' ? 'running' : l.state;
  const said = {
    waiting: '',
    done: 'GitHub is connected.',
    failed: l.reason ?? 'The GitHub login failed.',
    cancelled: 'The GitHub login was cancelled.',
  }[l.state];
  return {
    id: at.id,
    kind: 'github',
    state,
    stage: 'waiting',
    said,
    cancellable: state === 'running',
    started_at: at.started,
    ...(at.ended !== undefined && { ended_at: at.ended }),
  };
}

export class FakeGithub implements ActionSource {
  connections: Connection[] = [];
  private logins = new Map<string, Login>();
  /** When each login was first seen waiting and first seen ended: the row keeps its times, a read does not move them. */
  private seen = new Map<string, { id: number; started: number; ended?: number }>();
  /** Who started each login, the ended ones too. */
  private startedBy = new Map<string, string>();
  loginMs = 3000;
  /** Set, the next connection ends failed with this instead of connecting. */
  failWith: string | undefined;

  private readonly host: Host;

  constructor(host: Host) {
    this.host = host;
  }

  /** The connection whose last_action is id, for action.cancel: its own cancel, as the caller makes it. */
  findAction(id: number, by: Canceller) {
    const login = [...this.logins.values()].find((l) => this.seen.get(l.login_id)?.id === id);
    if (!login) return undefined;
    const action = connectionOf(login, this.timesOf(login));
    return { action, cancel: () => this.cancelConnection(login.login_id, by) };
  }

  private timesOf(l: Login) {
    const now = Math.floor(Date.now() / 1000);
    const t = this.seen.get(l.login_id) ?? { id: nextActionId(), started: now };
    if (l.state !== 'waiting' && t.ended === undefined) t.ended = now;
    this.seen.set(l.login_id, t);
    return t;
  }

  /** What action.cancel of a connection does: a login of the caller's own is stopped, one that ended is accepted. */
  cancelConnection(login_id: string, { caller, ok }: { caller: string; ok: (said: string, extra?: object) => object }): unknown {
    const id = String(login_id);
    const person = this.startedBy.get(id);
    if (!person) throw new Failure('not_found', `no such login: ${id}`, { what: 'login', name: id });
    if (person !== caller) throw refused({ gate: 'role', reason: "this GitHub login is another person's" });
    const l = this.logins.get(caller);
    if (l?.login_id === id && l.state === 'waiting') this.move(caller, { ...l, state: 'cancelled' });
    return ok('Cancelled.');
  }

  call(method: string, p: Record<string, unknown>, by: { caller: string; ok: (said: string, extra?: object) => object }): unknown {
    const { caller, ok } = by;
    switch (method) {
      case 'github.list': {
        const login = this.logins.get(caller);
        return {
          connections: this.connections.map((c) => this.listed(c)),
          ...(login ? { login: { ...login }, last_action: connectionOf(login, this.timesOf(login)) } : {}),
        };
      }
      case 'github.connect':
        return this.connect({ caller, machine: typeof p.machine === 'string' ? p.machine : SELF_NODE, ok });
      case 'github.disconnect': {
        const name = String(p.login);
        const at = this.connections.filter((c) => c.login === name && c.machine === p.machine && !c.disconnecting);
        if (!at.length) throw new Failure('not_found', `${name} is not connected there`, { what: 'login', name });
        if (!at.some((c) => c.person === caller)) throw refused({ gate: 'role', reason: "this GitHub connection is another person's" });
        const mine = (c: Connection) => c.person === caller && c.login === name && c.machine === p.machine;
        const wasRefused = at.some((c) => mine(c) && c.refused);
        this.connections = this.host.admin.offline?.(String(p.machine))
          ? this.connections.map((c) => (mine(c) ? { ...c, refused: undefined, disconnecting: true } : c))
          : this.connections.filter((c) => !mine(c));
        const l = this.logins.get(caller);
        if (l?.state === 'waiting' && l.machine === p.machine) this.logins.set(caller, { ...l, state: 'cancelled' });
        this.host.emit('people', 'people.changed', {});
        if (wasRefused) this.host.emit('for_you', 'for_you.changed', {});
        return ok('Disconnected.');
      }
      default:
        return null;
    }
  }

  /** requests.view's warnings of person's refused connections, one a device, also while a new login of theirs waits. */
  warnings(person: string): Warning[] {
    return this.connections.flatMap((c): Warning[] => {
      if (c.person !== person || !c.refused) return [];
      const machine_name = this.host.admin.nodeName(c.machine);
      return [
        {
          task: null,
          title: `GitHub sign-in ended on ${machine_name}`,
          kind: 'warning',
          source: 'machine',
          id: `github:${c.person}@${c.machine}`,
          agent: null,
          ask: null,
          warning: { kind: 'github', machine: c.machine, machine_name, login: c.login, reason: 'ended' },
          items: [],
          unread: 0,
          first_unread: null,
          last_at: c.refused,
        },
      ];
    });
  }

  private listed({ refused: since, disconnecting, ...c }: Connection) {
    const login = this.logins.get(c.person);
    const connecting = login?.state === 'waiting' && login.machine === c.machine;
    const state = disconnecting ? 'disconnecting' : connecting ? 'connecting' : since ? 'refused' : 'connected';
    return { ...c, machine_name: this.host.admin.nodeName(c.machine), state, reason: since ? 'ended' : null };
  }

  private connect({ caller, machine, ok }: { caller: string; machine: string; ok: (said: string, extra?: object) => object }): object {
    if (this.logins.get(caller)?.state === 'waiting')
      throw new Failure('refused', 'a GitHub login of yours is already waiting', { reason: 'logging_in', gate: 'state' });
    if (this.connections.some((c) => c.person === caller && c.machine === machine && c.disconnecting))
      throw refused({ gate: 'state', reason: 'a login cannot start in this state' });
    const login_id = `gh-${this.startedBy.size + 1}`;
    this.startedBy.set(login_id, caller);
    this.move(caller, { login_id, state: 'waiting', machine });
    const end = () => {
      if (this.logins.get(caller)?.login_id !== login_id || this.logins.get(caller)?.state !== 'waiting') return;
      if (this.failWith) {
        this.move(caller, { login_id, state: 'failed', machine, reason: this.failWith });
        return;
      }
      const wasRefused = this.connections.some((c) => c.person === caller && c.machine === machine && c.refused);
      this.connections = [
        ...this.connections.filter((c) => c.person !== caller || c.machine !== machine),
        { person: caller, login: 'octo-fake', name: 'Octo Fake', machine },
      ];
      this.move(caller, { login_id, state: 'done', machine, account: 'octo-fake' });
      if (wasRefused) this.host.emit('for_you', 'for_you.changed', {});
    };
    setTimeout(end, this.loginMs).unref();
    const started = this.logins.get(caller)!;
    const action = connectionOf(started, this.timesOf(started));
    return ok('Login started.', { login_id, state: 'waiting', url: 'https://github.com/login/device', device_code: DEVICE_CODE, action });
  }

  private move(caller: string, l: Login): void {
    this.logins.set(caller, l);
    this.host.emit('people', 'people.changed', {});
  }
}

const githubs = new WeakMap<ModuleHost, FakeGithub>();
export function githubOf(d: ModuleHost): FakeGithub {
  let g = githubs.get(d);
  if (!g) githubs.set(d, (g = new FakeGithub(d)));
  return g;
}

/** Tells the apps when the main computer's sign-in moves, and puts the refused sign-ins' warnings in requests.view. */
export function followAccounts(d: ModuleHost & { pairing: { signin: FakeSignIn } }): void {
  // The sign-in is the owner's to mend; a GitHub connection is its own person's.
  d.tasks.accountWarnings = (person) => [...(person === OWNER ? d.pairing.signin.warnings() : []), ...githubOf(d).warnings(person)];
  d.pairing.signin.onChange = () => {
    d.emit('people', 'people.changed', {});
    d.emit('for_you', 'for_you.changed', {});
  };
}
