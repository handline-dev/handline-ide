// Secret asks (hl propose secret): proposal.list shows each named secret with its change (op add, remove or mode) and when the one it
// names is kept already, proposal.secret_save makes every change as secret.set, secret.remove and secret.mode do and approves the ask, and
// proposal.decide denies one, and approves only one that gives no value (it moves or deletes kept ones), as its save.
import type { Proposal } from '@handline/contract';
import { viewerOf } from '#src/conn.ts';
import { badRequest, Failure, refused, settled } from '#src/errors.ts';
import type { Call } from '#src/handlers.ts';
import { identOf } from '#src/names.ts';
import type { Session } from '#src/session.ts';
import { dropSecret, keepSecret, keptAt } from '#src/settingsreg.ts';
import { agentOf } from '#src/tempview.ts';

type Named = NonNullable<Proposal['secret']>['names'][number];

/** Where an ask's changes are made: its agent (a temp's: the agent it was hired from), or that agent's workspace. */
function targetOf(sessions: Map<string, Session>, p: Proposal): string {
  const agent = agentOf(sessions, p.agent);
  return p.secret?.scope === 'workspace' ? `workspace:${identOf(agent).workspace}` : agent;
}

/** As the daemon's view: an add carries kept_at while one is kept in its mode, a mode change while one is kept in its mode before, and
 * a remove gives the mode it is kept in now. */
export function withKept(sessions: Map<string, Session>, p: Proposal): Proposal {
  if (p.kind !== 'secret' || !p.secret) return p;
  const target = targetOf(sessions, p);
  const names = p.secret.names.map(({ kept_at: _, ...n }): Named => {
    const runs = n.op === 'remove' ? !!keptAt(sessions, { target, name: n.name, runsOnly: true }) : n.runs_only;
    const kept = keptAt(sessions, { target, name: n.name, runsOnly: n.op === 'mode' ? !runs : runs });
    return { ...n, runs_only: runs, ...(kept ? { kept_at: kept } : {}) };
  });
  return { ...p, secret: { ...p.secret, names } };
}

/** proposal.decide's approve of an ask that adds a secret: refused, as only its values answer it. */
export function refuseApprove(p: Proposal): void {
  if (p.kind === 'secret' && givesValue(p))
    throw refused({ gate: 'state', reason: `proposal ${p.id} asks for secrets: answer it with their values (proposal.secret_save)` });
}

/** Whether an ask adds a secret, so only its values answer it; one that only moves and deletes kept ones is answered by an Allow. */
export const givesValue = (p: Proposal): boolean => !!p.secret?.names.some((n) => n.op === 'add');

const gate = (g: string, msg: string, proposal: Proposal) => new Failure('refused', msg, { reason: msg, gate: g, proposal });

/** The values an answer gives, by name: each a name added, its value text; an empty one leaves one kept as it is. */
function valuesOf(p: Proposal, raw: unknown): Map<string, string> {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) throw badRequest('values maps each asked name to its value', 'values');
  const asked = new Set(p.secret?.names.filter((n) => n.op === 'add').map((n) => n.name));
  const given = new Map<string, string>();
  for (const [name, v] of Object.entries(raw)) {
    if (typeof v !== 'string') throw badRequest(`${name}'s value is text`, 'values');
    if (!asked.has(name)) throw badRequest(`${name} was not asked for in proposal ${p.id}`, 'values');
    if (v.includes('\0') || v.includes('\uFFFD'))
      throw badRequest(`${name}: is not text: a binary file cannot be kept as a secret; keep its text form (a .p8 key is text)`, 'values');
    if (v) given.set(name, v);
  }
  return given;
}

/** What the asking agent is told of an answered ask, by change, as the daemon says it. */
function said(names: Named[], scope: string | undefined): string {
  const of = (keep: (n: Named) => boolean) =>
    names
      .filter(keep)
      .map((n) => n.name)
      .sort()
      .join(', ');
  const adds = of((n) => n.op === 'add');
  const toRuns = of((n) => n.op === 'mode' && n.runs_only);
  const toEnv = of((n) => n.op === 'mode' && !n.runs_only);
  const removed = of((n) => n.op === 'remove');
  const runs = names.some((n) => n.op === 'add' && n.runs_only);
  const where = scope === 'workspace' ? 'in each session started from now on' : 'in your next session';
  const addedWhere = runs ? 'for your runs only' : scope === 'workspace' ? `for your workspace; ${where}` : where;
  const parts = [
    adds && `saved: ${adds} (${addedWhere})`,
    toRuns && `moved to runs only: ${toRuns}`,
    toEnv && `moved to your sessions: ${toEnv} (${where})`,
    removed && `deleted: ${removed}`,
  ];
  return parts.filter(Boolean).join('; ');
}

export const SECRET_ASK_HANDLERS: Record<string, (h: Call) => unknown> = {
  'proposal.secret_save': ({ c, p, script }) => {
    const book = script.proposals;
    const prop = book.find(p.proposal, viewerOf(c));
    if (prop.kind !== 'secret' || !prop.secret)
      throw refused({ gate: 'state', reason: `proposal ${prop.id} asks for no secrets: decide it with proposal.decide` });
    if (prop.state !== 'open') throw settled({ outcome: prop.state, same: prop.state === 'approved' }, { proposal: prop });
    if (typeof p.subject !== 'string' || !p.subject) throw badRequest('subject is the digest proposal.list showed', 'subject');
    if (p.subject !== prop.subject) throw gate('proposal_changed', `proposal ${prop.id} changed after you read it: read it again`, prop);
    const given = valuesOf(prop, p.values);
    const { names } = withKept(script.sessions, prop).secret!;
    const missing = names.filter((n) => n.op === 'add' && !n.kept_at && !given.has(n.name)).map((n) => n.name);
    if (missing.length) throw badRequest(`give a value for ${missing.join(', ')}`, 'values');
    const target = targetOf(script.sessions, prop);
    const kept = (name: string) => [true, false].some((runsOnly) => keptAt(script.sessions, { target, name, runsOnly }));
    const gone = names.find((n) => n.op === 'mode' && !kept(n.name));
    if (gone) throw refused({ gate: 'state', reason: `${gone.name} is no longer kept, so it cannot be moved: deny the ask` });
    for (const n of names) {
      if (n.op === 'remove') dropSecret(script.sessions, { target, name: n.name });
      else if (n.op === 'mode' || given.has(n.name)) keepSecret(script.sessions, { target, name: n.name, runsOnly: n.runs_only });
    }
    book.settle({ p: prop, state: 'approved' });
    return script.accepted(said(names, prop.secret.scope));
  },
};
