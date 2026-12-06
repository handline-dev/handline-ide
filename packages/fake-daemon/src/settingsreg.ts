// The fake daemon's settings registry over a fixed set of rows, as the live one answers: settings.list at the cluster, an agent, a
// workspace or a device, setting.set at each (Accepted), and spend.week; enough for the settings screens and Cmd-K.
import { LOOKS, type Methods } from '@handline/contract';
import { badRequest, invalidParams, refused } from '#src/errors.ts';
import { lookOf } from '#src/looks.ts';
import type { Session } from '#src/session.ts';

type Item = Methods['settings.list']['result']['settings'][number];

const item = (i: Partial<Item> & Pick<Item, 'key' | 'label' | 'group' | 'kind' | 'value'>): Item => ({
  scopes: ['cluster', 'agent'],
  default: i.value,
  differs: false,
  changed_by: null,
  changed_at: null,
  ...i,
});

const seed = (): Item[] => [
  item({ key: 'model', label: 'Model', group: 'Cost', kind: 'text', value: 'opus' }),
  item({
    key: 'effort',
    label: 'Effort',
    group: 'Cost',
    kind: 'choice',
    choices: ['low', 'medium', 'high', 'xhigh', 'max'],
    value: 'high',
  }),
  item({ key: 'context_k', label: 'Context limit', group: 'Cost', kind: 'int', min: 1, value: 300 }),
  item({
    key: 'review_flow',
    label: 'Founder reviews finished work',
    group: 'Review',
    kind: 'bool',
    scopes: ['cluster'],
    value: false,
    widens: 'off',
  }),
  item({
    key: 'review_required',
    label: 'Review needed',
    group: 'Review',
    kind: 'bool',
    scopes: ['cluster', 'workspace'],
    value: true,
    widens: 'off',
  }),
  item({ key: 'screen_block', label: 'Block captures', group: 'Screen capture', kind: 'bool', value: true, widens: 'off' }),
  item({
    key: 'mode',
    label: 'Permission mode',
    group: 'Claude Code',
    kind: 'choice',
    choices: ['default', 'acceptEdits', 'auto', 'bypassPermissions'],
    value: 'default',
    widens: 'raise',
  }),
  item({ key: 'env.NODE_ENV', label: 'NODE_ENV', group: 'Environment', kind: 'text', value: 'development' }),
  item({ key: 'env.PORT', label: 'PORT', group: 'Environment', kind: 'text', value: '5173' }),
  item({ key: 'park_timeout_s', label: 'Idle close', group: 'Sessions', kind: 'int', min: 0, value: 600 }),
  // the agent's own row of the people sheet, no default: one the daemon gave (looks.ts), or none yet
  item({ key: 'look', label: 'Look', group: 'General', kind: 'int', scopes: ['agent'], min: 0, max: LOOKS.count - 1, value: null }),
  item({ key: 'undo_s', label: 'Undo', group: 'General', kind: 'int', scopes: ['cluster'], min: 0, max: 30, value: 5 }),
  // a device's Mac app keeps it; the fake runs no Mac app, so it has no value and setting.set is refused
  item({
    key: 'update_channel',
    label: 'Update channel',
    group: 'General',
    kind: 'choice',
    scopes: ['device'],
    choices: ['stable', 'nightly', 'canary'],
    value: null,
    default: null,
  }),
];

type Scope = Item['scopes'][number];
/** The cluster's rows, and each agent's and workspace's own values by `<scope>:<target>:<key>`. */
type Kept = { rows: Item[]; own: Map<string, unknown>; sessions: Map<string, Session> };
const kept = new WeakMap<object, Kept>();

/** The agents' own values the fake starts with, so the cluster rows have agents that differ. */
const seedOwn = (): Map<string, unknown> =>
  new Map<string, unknown>([
    ...['a2', 'a3', 'a4'].map((a) => [`agent:${a}:model`, 'sonnet'] as const),
    ...['a1', 'a2', 'a3', 'a4', 'a5'].map((a) => [`agent:${a}:effort`, 'medium'] as const),
    ...['a2', 'a3', 'a4'].map((a) => [`agent:${a}:context_k`, 200] as const),
    ['agent:a2:mode', 'auto'] as const,
    ['agent:handline.term-build:env.PORT', '5174'] as const, // local-ref-ok
  ]);

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

/** The scope and target a call names, as the live daemon reads agent, workspace and device; the cluster for none. */
function scopeOf(p: Record<string, unknown>): { scope: Scope; target: string } {
  const named = (['agent', 'workspace', 'device'] as const).filter((k) => p[k] !== undefined && p[k] !== null);
  if (named.length > 1) throw badRequest('name one of agent, workspace and device', named[1]);
  const scope = named[0];
  if (!scope) return { scope: 'cluster', target: '' };
  const target = p[scope];
  if (typeof target !== 'string' || (scope !== 'device' && !target)) throw badRequest(`${scope} names one`, scope);
  return { scope, target: scope === 'device' && !target ? 'local' : target };
}

/** A cluster row as it reads at scope and target: its own value there, else the cluster's, which is then its default; at the
 * cluster, the agents (a rule: the workspaces) whose own value differs from it. */
function at(k: Kept, r: Item, { scope, target }: { scope: Scope; target: string }): Item {
  if (scope === 'device') return r;
  if (scope === 'cluster') {
    const below = r.scopes.find((x) => x === 'agent' || x === 'workspace');
    if (!below) return r;
    const differ = [...k.own]
      .filter(([key, v]) => key.startsWith(`${below}:`) && key.endsWith(`:${r.key}`) && !same(v, r.value))
      .map(([key]) => key.split(':')[1]);
    return { ...r, differ };
  }
  const s = r.key === 'look' ? k.sessions.get(target) : undefined;
  if (s) return { ...r, value: lookOf(s), differs: lookOf(s) !== null, differ: undefined };
  const mine = `${scope}:${target}:${r.key}`;
  const value = k.own.has(mine) ? k.own.get(mine) : r.value;
  return { ...r, value, default: r.value, differs: !same(value, r.value), differ: undefined };
}

function kindOK(r: Item, v: unknown): boolean {
  switch (r.kind) {
    case 'bool':
      return typeof v === 'boolean';
    case 'int':
      return Number.isInteger(v) && (v as number) >= (r.min ?? -Infinity) && (v as number) <= (r.max ?? Infinity);
    case 'choice':
      return typeof v === 'string' && !!r.choices?.includes(v);
    case 'list':
      return Array.isArray(v) && v.every((x) => typeof x === 'string');
  }
  return typeof v === 'string';
}

function set(k: Kept, p: Record<string, unknown>): string {
  const r = k.rows.find((x) => x.key === p.key);
  if (!r) throw badRequest(`"${String(p.key)}" is not a setting: settings.list names them`, 'key');
  const { scope, target } = scopeOf(p);
  if (!r.scopes.includes(scope)) throw badRequest(`${r.key} is kept at ${r.scopes.join(' and ')}, not at ${scope}`, scope);
  const reset = p.reset === true;
  if (reset && p.value !== undefined) throw badRequest('give value or reset, not both', 'value');
  if (!reset && (p.value === undefined || p.value === null))
    throw badRequest("value is the setting's new value; reset puts back its default", 'value');
  if (!reset && !kindOK(r, p.value)) throw invalidParams(`${r.key} takes a ${r.kind} value`, 'value');
  if (scope === 'device') throw refused({ gate: 'app', reason: 'no Mac app that reads updates is open on this machine' });
  const at = k.rows.indexOf(r);
  const s = r.key === 'look' ? k.sessions.get(target) : undefined;
  if (s)
    s.settings.look = reset ? '' : String(p.value); // reset: the daemon gives one again
  else if (scope === 'cluster') {
    k.rows[at] = reset ? { ...r, value: r.default, differs: false } : { ...r, value: p.value, differs: !same(p.value, r.default) };
  } else if (reset) k.own.delete(`${scope}:${target}:${r.key}`);
  else k.own.set(`${scope}:${target}:${r.key}`, p.value);
  return reset ? `${r.key} back to its default` : `${r.key} set`;
}

const SPENDERS = ['handline.term-build', 'handline.architect', 'handline.auditor', 'handline.guide', 'handline.lead']; // local-ref-ok

function spend(since: number): Methods['spend.week']['result'] {
  return {
    since,
    usd: 3104.2,
    by_model: [
      { model: 'opus', usd: 2762.7, share: 0.89 },
      { model: 'sonnet', usd: 279.4, share: 0.09 },
      { model: 'haiku', usd: 62.1, share: 0.02 },
    ],
    agents: SPENDERS.map((agent, i) => ({
      agent,
      usd: 212 - i * 30,
      tasks_done: 38 - i * 5,
      median_task_usd: 2.4 + i / 10,
    })),
  };
}

/** Secret names and set times by `<agent>`; a value is taken and dropped, as the live daemon never answers one. */
const secrets = new WeakMap<object, Map<string, { name: string; set_at: string }[]>>();

function secretCall(host: object, method: string, p: Record<string, unknown>): { value: unknown } | null {
  if (method !== 'secrets.list' && method !== 'secret.set' && method !== 'secret.remove') return null;
  const all = secrets.get(host) ?? new Map([['handline.term-build', [{ name: 'RUNWARE_API_KEY', set_at: '2026-11-12T09:00:00Z' }]]]); // local-ref-ok
  secrets.set(host, all);
  const agent = String(p.agent ?? '');
  const mine = (all.get(agent) ?? []).filter((s) => s.name !== p.name || method === 'secrets.list');
  if (method === 'secrets.list') return { value: { secrets: mine.map((s) => ({ ...s, scope: 'agent', target: agent })) } };
  if (method === 'secret.set') mine.push({ name: String(p.name), set_at: new Date().toISOString() });
  all.set(agent, mine);
  return { value: { accepted: true, said: `${String(p.name)} ${method === 'secret.set' ? 'saved' : 'removed'}` } };
}

/** The answer to a registry read or write; null for any other method. */
/** Whether the registry's rows list key. */
export const regKnows = (key: string) => seed().some((r) => r.key === key);

/** What key goes back to on a reset, where the registry's rows list it. */
export const regDefault = (key: string): unknown => seed().find((r) => r.key === key)?.default;

export function settingsRegCall(
  host: { sessions: Map<string, Session> },
  method: string,
  p: Record<string, unknown>,
): { value: unknown } | null {
  const secret = secretCall(host, method, p);
  if (secret) return secret;
  if (method === 'spend.week') return { value: spend(Math.floor(Date.now() / 1000) - 3 * 86400) };
  if (method !== 'settings.list' && method !== 'setting.set') return null;
  const k = kept.get(host) ?? { rows: seed(), own: seedOwn(), sessions: host.sessions };
  kept.set(host, k);
  if (method === 'setting.set') return { value: { accepted: true, said: set(k, p) } };
  const where = scopeOf(p);
  const settings = k.rows.filter((r) => r.scopes.includes(where.scope)).map((r) => at(k, r, where));
  return { value: { ...where, settings } };
}
