import { createHash } from 'node:crypto';
import type { Account, LoginNeed, RequestsViewRow } from '@handline/contract';
import { Failure, invalidParams } from '#src/errors.ts';
import type { ModuleHost } from '#src/modules.ts';
import { SELF_NODE } from '#src/usage.ts';
import { identOf } from '#src/names.ts';
import type { Session } from '#src/session.ts';

export function loginNeedFor<Row extends Record<string, unknown>>(row: Row, person: string): Row {
  return row.needs_login != null && (!person || row.owner !== person) ? { ...row, needs_login: null } : row;
}

export function workspaceMoveLoginNeeds(d: ModuleHost, p: Record<string, unknown>, person: string) {
  if (typeof p.workspace !== 'string' || !p.workspace.trim()) throw invalidParams("workspace is a workspace's key or name", 'workspace');
  if (typeof p.machine !== 'string' || !p.machine.trim()) throw invalidParams("machine is a machine's node id", 'machine');
  const workspace = d.spaces.list().find((row) => row.key === p.workspace || row.name === p.workspace);
  if (!workspace) throw new Failure('not_found', 'workspace not found');
  const device = d.admin.moveSide(p.machine);
  if (!device || device.down || device.runs || p.machine === (workspace.machine ?? SELF_NODE)) return { needs: [] };
  const sessions = [...d.sessions.values()].filter((s) => {
    const identity = identOf(s.fx.name, s.fx.view?.hired_from);
    return identity.workspace === workspace.key && identity.owner === person;
  });
  const accounts = d.accounts.list().accounts.filter((account) => account.person?.key === person);
  const allowed = d.rules.allowedAccounts(workspace.key);
  return { needs: moveNeeds({ sessions, accounts, machine: p.machine, allowed }) };
}

function moveNeeds({
  sessions,
  accounts,
  machine,
  allowed,
}: {
  sessions: Session[];
  accounts: Account[];
  machine: string;
  allowed: readonly string[] | undefined;
}) {
  const groups = new Map<string, { login_need: LoginNeed; agent_count: number; current: Map<string, number> }>();
  for (const s of sessions) {
    const vendor = s.settings.vendor ?? 'claude';
    const pin = s.settings.account;
    const eligible = accounts.filter(
      (a) => a.vendor === vendor && !a.paused && (!pin || pin === a.name) && (!allowed || allowed.includes(a.name)),
    );
    if (eligible.some((a) => a.machines.includes(machine)) || ((pin || allowed) && eligible.length === 0)) continue;
    const key = JSON.stringify([vendor, pin]);
    const group = groups.get(key) ?? {
      login_need: { machine, vendor, accounts: eligible.map((a) => a.name) },
      agent_count: 0,
      current: new Map(),
    };
    group.agent_count++;
    const current = s.fx.account;
    if (current) group.current.set(current, (group.current.get(current) ?? 0) + 1);
    groups.set(key, group);
  }
  return [...groups.values()].map(({ current, ...group }) => {
    group.login_need.accounts.sort((a, b) => (current.get(b) ?? 0) - (current.get(a) ?? 0));
    return group;
  });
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
