// The reader's own seat that waits for an account (AgentView.seat_wait no_account, seat_login) follows the accounts they add and log in.
import type { Account, Topic } from '@handline/contract';
import { view, type Session, type TaskCounter } from '#src/session.ts';

interface Host {
  readonly sessions: Map<string, Session>;
  readonly tasks: TaskCounter;
  readonly spaces: { machineOf(agent: string): string };
  emit(topic: Topic, type: string, f: { agent: string; data: Record<string, unknown> }): void;
}

/** An account was added or its login moved: each seat waiting for one of its vendor can start once it is logged in on its machine, and names it until then. */
/** An account was removed: a seat that named it waits for an account of its vendor again. */
export function seatsForget(d: Host, name: string): void {
  for (const s of d.sessions.values()) {
    const { seat_wait, seat_login } = s.fx.view ?? {};
    if (seat_wait !== 'no_account' || seat_login?.account !== name) continue;
    s.fx.view = { ...s.fx.view, seat_login: { ...seat_login, account: null } };
    d.emit('agents', 'agent.changed', { agent: s.fx.name, data: view(s, d.tasks) });
  }
}

export function seatsFollow(d: Host, a: Account): void {
  for (const s of d.sessions.values()) {
    const { seat_wait, seat_login } = s.fx.view ?? {};
    if (seat_wait !== 'no_account' || seat_login?.vendor !== a.vendor) continue;
    const next = a.machines.includes(d.spaces.machineOf(s.fx.name))
      ? { seat_wait: null, seat_login: null }
      : { seat_wait, seat_login: { vendor: a.vendor, account: seat_login.account ?? a.name } };
    s.fx.view = { ...s.fx.view, ...next };
    d.emit('agents', 'agent.changed', { agent: s.fx.name, data: view(s, d.tasks) });
  }
}
