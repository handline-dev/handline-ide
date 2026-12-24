import { createHash } from 'node:crypto';
import type { RequestsViewRow } from '@handline/contract';
import { identOf } from '#src/names.ts';
import type { Session } from '#src/session.ts';

export function loginNeedFor<Row extends Record<string, unknown>>(row: Row, person: string): Row {
  return row.needs_login != null && (!person || row.owner !== person) ? { ...row, needs_login: null } : row;
}

export function loginRequests(sessions: Iterable<Session>, person: string): RequestsViewRow[] {
  const rows = new Map<string, RequestsViewRow>();
  for (const s of sessions) {
    const need = s.fx.view?.needs_login;
    const owner = identOf(s.fx.name).owner;
    if (!need || !s.fx.task || owner !== person) continue;
    const pin = s.settings.account || '';
    const id = 'login-' + createHash('sha256').update([need.machine, need.vendor, pin].join('\0')).digest('hex');
    const row = rows.get(id);
    if (row?.agents && row.login_need) {
      row.agents.push(s.fx.name);
      row.login_need.accounts = [...new Set([...row.login_need.accounts, ...need.accounts])];
      continue;
    }
    rows.set(id, {
      task: null,
      title: `Log in to ${pin || need.vendor}`,
      kind: 'decide',
      items: [],
      unread: 0,
      first_unread: null,
      last_at: s.since,
      source: 'login',
      id,
      login_need: { ...need },
      agents: [s.fx.name],
      state: null,
      my_turn: false,
      need: 'decision',
      proposal: null,
      new: false,
      workspace: null,
    });
  }
  return [...rows.values()];
}
