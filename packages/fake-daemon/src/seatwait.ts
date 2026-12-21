import type { Account, Topic } from '@handline/contract';
import { identOf, OWNER } from '#src/names.ts';
import { view, type Session, type TaskCounter } from '#src/session.ts';

interface Host {
  readonly sessions: Map<string, Session>;
  readonly tasks: TaskCounter;
  emit(topic: Topic, type: string, f: { agent?: string; data: Record<string, unknown> }): void;
}

function changed(d: Host, s: Session): void {
  d.emit('agents', 'agent.changed', { agent: s.fx.name, data: view(s, d.tasks) });
  if (s.fx.task) d.emit('for_you', 'for_you.changed', { data: {} });
}

export function seatsForget(d: Host, name: string): void {
  for (const s of d.sessions.values()) {
    const need = s.fx.view?.needs_login;
    if (!need?.accounts.includes(name)) continue;
    s.fx.view = { ...s.fx.view, needs_login: { ...need, accounts: need.accounts.filter((account) => account !== name) } };
    changed(d, s);
  }
}

export function seatsFollow(d: Host, a: Account): void {
  for (const s of d.sessions.values()) {
    const need = s.fx.view?.needs_login;
    const owner = identOf(s.fx.name).owner;
    if (!need || need.vendor !== a.vendor || (a.person?.key ?? OWNER) !== owner) continue;
    const pin = s.settings.account;
    if (pin && a.name !== pin) continue;
    if (a.machines.includes(need.machine)) {
      s.fx.view = { ...s.fx.view, seat_wait: null, needs_login: null };
    } else {
      if (need.accounts.includes(a.name)) continue;
      s.fx.view = { ...s.fx.view, needs_login: { ...need, accounts: [...need.accounts, a.name] } };
    }
    changed(d, s);
  }
}
