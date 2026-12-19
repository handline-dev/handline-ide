// Secret asks (hl propose secret): proposal.list shows each asked name with when it is kept already, proposal.secret_save keeps the
// owner's values as secret.set does and approves the ask, and proposal.decide denies one but never approves it.
import type { Proposal } from '@handline/contract';
import { badRequest, Failure, refused } from '#src/errors.ts';
import type { Call } from '#src/handlers.ts';
import { identOf } from '#src/names.ts';
import type { Session } from '#src/session.ts';
import { keepSecret, keptAt } from '#src/settingsreg.ts';
import { agentOf } from '#src/tempview.ts';

/** Where an ask's values are kept: its agent (a temp's: the agent it was hired from), or that agent's workspace. */
function targetOf(sessions: Map<string, Session>, p: Proposal): string {
  const agent = agentOf(sessions, p.agent);
  return p.secret?.scope === 'workspace' ? `workspace:${identOf(agent).workspace}` : agent;
}

/** As the daemon's view: each asked name carries kept_at while one is kept at that scope and mode. */
export function withKept(sessions: Map<string, Session>, p: Proposal): Proposal {
  if (p.kind !== 'secret' || !p.secret) return p;
  const target = targetOf(sessions, p);
  const names = p.secret.names.map(({ kept_at: _, ...n }) => {
    const at = keptAt(sessions, { target, name: n.name, runsOnly: n.runs_only });
    return at ? { ...n, kept_at: at } : n;
  });
  return { ...p, secret: { ...p.secret, names } };
}

/** proposal.decide's approve of an ask: refused, as only its values answer it. */
export function refuseApprove(p: Proposal): void {
  if (p.kind === 'secret')
    throw refused({ gate: 'state', reason: `proposal ${p.id} asks for secrets: answer it with their values (proposal.secret_save)` });
}

const gate = (g: string, msg: string, proposal: Proposal) => new Failure('refused', msg, { reason: msg, gate: g, proposal });

/** The values an answer gives, by name: each a name asked, its value text; an empty one leaves one kept as it is. */
function valuesOf(p: Proposal, raw: unknown): Map<string, string> {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) throw badRequest('values maps each asked name to its value', 'values');
  const asked = new Set(p.secret?.names.map((n) => n.name));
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

export const SECRET_ASK_HANDLERS: Record<string, (h: Call) => unknown> = {
  'proposal.secret_save': ({ p, script }) => {
    const book = script.proposals;
    const prop = book.find(p.proposal);
    if (prop.kind !== 'secret' || !prop.secret)
      throw refused({ gate: 'state', reason: `proposal ${prop.id} asks for no secrets: decide it with proposal.decide` });
    if (prop.state !== 'open') throw gate('proposal_settled', `proposal ${prop.id} is already ${prop.state}`, prop);
    if (typeof p.subject !== 'string' || !p.subject) throw badRequest('subject is the digest proposal.list showed', 'subject');
    if (p.subject !== prop.subject) throw gate('proposal_changed', `proposal ${prop.id} changed after you read it: read it again`, prop);
    const given = valuesOf(prop, p.values);
    const { names } = withKept(script.sessions, prop).secret!;
    const missing = names.filter((n) => !n.kept_at && !given.has(n.name)).map((n) => n.name);
    if (missing.length) throw badRequest(`give a value for ${missing.join(', ')}`, 'values');
    const target = targetOf(script.sessions, prop);
    for (const n of names) if (given.has(n.name)) keepSecret(script.sessions, { target, name: n.name, runsOnly: n.runs_only });
    book.settle({ p: prop, state: 'approved' });
    const where = names[0]?.runs_only
      ? 'for your runs only'
      : prop.secret.scope === 'workspace'
        ? 'for your workspace; in each session started from now on'
        : 'in your next session';
    return script.accepted(`saved: ${names.map((n) => n.name).join(', ')} (${where})`);
  },
};
