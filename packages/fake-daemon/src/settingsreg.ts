// The fake daemon's settings registry over a fixed set of rows, as the live one answers: settings.list at the cluster, an agent, a
// workspace or a device, setting.set at each (Accepted), and spend.week; enough for the settings screens and Cmd-K.
import type { FakeNodeLimits } from '#src/nodelimits.ts';
import { ENV_SETTING, SETTINGS, type Methods, type RegistryKey, type SettingDef } from '@handline/contract';
import { badRequest, invalidParams, refused, unknownSetting } from '#src/errors.ts';
import { LOOK_RULE, lookIn, lookOf } from '#src/looks.ts';
import type { Session } from '#src/session.ts';
import { agentOf, hiredFrom, keeperOf } from '#src/tempview.ts';
import { identOf } from '#src/names.ts';
import { effortFor } from '#src/toolmodels.ts';
import type { FakeRules } from '#src/workspacerules.ts';
import type { FakeShare } from '#src/share.ts';
import { DEFAULTS } from '#src/settings-defaults.ts';

type Item = Methods['settings.list']['result']['settings'][number];

/** A row of the registry (contract/settings.gen.ts) at the cluster, holding value, which is then also its default. */
function row(key: RegistryKey, value: unknown = SETTINGS[key].default): Item {
  const d: SettingDef = SETTINGS[key];
  return {
    key,
    label: d.label,
    group: d.group,
    kind: d.kind,
    scopes: [...d.scopes],
    ...(d.choices && { choices: [...d.choices] }),
    ...(d.min !== undefined && { min: d.min }),
    ...(d.max !== undefined && { max: d.max }),
    ...('surface' in d && { surface: true }),
    value,
    default: value,
    differs: false,
    changed_by: null,
    changed_at: null,
    effect: d.effect,
  };
}

/** An environment variable the cluster sets, as the registry lists one (env.<NAME>). */
const env = (name: string, value: string): Item => ({
  ...ENV_SETTING,
  key: `env.${name}`,
  label: name,
  scopes: [...ENV_SETTING.scopes],
  value,
  default: value,
  differs: false,
  changed_by: null,
  changed_at: null,
});

/** The registry's settings the fake does not list; every other one is a row, so a new setting is listed. */
const UNLISTED = new Set<RegistryKey>([
  ...(['default_model_codex', 'default_effort_codex', 'recent_asks', 'network_addresses', 'dev_mode', 'read_deadline'] as const),
  ...([
    'fold_required',
    'land_check',
    'handoff_check',
    'screen_check_by',
    'office_arrange',
    'office_hang',
    'mode_max',
    'tools_deny',
  ] as const),
  ...(['browser', 'sandbox', 'sandbox_allow', 'session_mode', 'repo', 'account_split', 'accounts', 'agent_cap', 'cluster_name'] as const),
  ...(['icon', 'tint', 'label', 'recover', 'paused', 'cycle', 'cycle_end', 'plan_fee'] as const),
]);

/** The rows the fake's sample cluster holds at another value than the built-in one. */
const SAMPLE: Partial<Record<RegistryKey, unknown>> = {
  model: 'opus',
  effort: 'high',
  review_required: true,
  // the team's; the daemon takes it from the main computer's app, which the fake does not run
  update_channel: 'stable',
  projects_folder: DEFAULTS.projects_folder,
};

const seed = (): Item[] => [
  ...(Object.keys(SETTINGS) as RegistryKey[]).filter((key) => !UNLISTED.has(key)).map((key) => row(key, SAMPLE[key])),
  env('NODE_ENV', 'development'),
  env('PORT', '5173'),
];

type Scope = Item['scopes'][number];
type Host = { sessions: Map<string, Session>; rules: FakeRules; admin?: { shares: FakeShare; limits: FakeNodeLimits } };
/** The cluster's rows, and each agent's and workspace's own values by `<scope>:<target>:<key>`. */
type Kept = Host & { rows: Item[]; own: Map<string, unknown> };
const kept = new WeakMap<object, Kept>();

/** The agents' own values the fake starts with, so the cluster rows have agents that differ. */
const seedOwn = (): Map<string, unknown> =>
  new Map<string, unknown>([
    ...['a2', 'a3', 'a4'].map((a) => [`agent:${a}:model`, 'sonnet'] as const),
    ...['a1', 'a2', 'a3', 'a4', 'a5'].map((a) => [`agent:${a}:effort`, 'medium'] as const),
    ...['a2', 'a3', 'a4'].map((a) => [`agent:${a}:context_k`, 200] as const),
    ['agent:a2:mode', 'plan'] as const,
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

/** Where own keeps key's value at scope and target: at a helper, its agent's unless it holds key itself (keeperOf). */
const ownKey = (k: Kept, { scope, target }: { scope: Scope; target: string }, key: string) =>
  `${scope}:${scope === 'agent' ? keeperOf(k.sessions, target, key) : target}:${key}`;

/** value of key as a session of agent starts with it: a mode held down to its workspace's mode_max, an effort its model takes. */
function inForce(k: Kept, agent: string, { key, value }: { key: string; value: unknown }): unknown {
  const s = k.sessions.get(agent); // the registry's own sample agents have none: no workspace, their model in own
  if (key === 'mode') {
    const ws = s ? (s.fx.view?.workspace ?? identOf(agent, hiredFrom(k.sessions, agent)).workspace) : '';
    return k.rules.capMode(ws, String(value));
  }
  if (key !== 'effort') return value;
  const model = s?.settings.model ?? k.own.get(`agent:${agent}:model`) ?? k.rows.find((r) => r.key === 'model')?.value;
  return effortFor(String(model), String(value));
}

/** A cluster row as it reads at scope and target: its own value there, else the cluster's, which is then its default; at the
 * cluster, the agents (a rule: the workspaces) whose own value differs from it. */
function at(k: Kept, r: Item, { scope, target }: { scope: Scope; target: string }): Item {
  if (scope === 'device') {
    if (r.key === 'cellular_limit') return k.admin?.limits.cellularRow(r, target) ?? r;
    if (r.key === 'own_tasks') return k.admin?.limits.ownRow(r, target) ?? r;
    return r.key === 'share' && k.admin ? k.admin.shares.row(r, target) : r;
  }
  if (scope === 'cluster') {
    const below = r.scopes.includes('agent') ? 'agent' : r.scopes.find((x) => x === 'workspace');
    if (!below) return r;
    const differ = [...k.own]
      .filter(([key, v]) => key.startsWith(`${below}:`) && key.endsWith(`:${r.key}`) && !same(v, r.value))
      .map(([key]) => key.split(':')[1]);
    return { ...r, differ };
  }
  const s = r.key === 'look' ? k.sessions.get(target) : undefined;
  if (s) return { ...r, value: s.settings.look || null, differs: lookOf(s) !== null, differ: undefined };
  const mine = ownKey(k, { scope, target }, r.key);
  const value = k.own.has(mine) ? k.own.get(mine) : r.value;
  const differs = !same(value, r.value); // of what is kept, so a value the cap or the model hides can still be reset
  const shown = (v: unknown) => (scope === 'agent' ? inForce(k, target, { key: r.key, value: v }) : v);
  return { ...r, value: shown(value), default: shown(r.value), differs, differ: undefined };
}

type Takes = Pick<SettingDef, 'kind' | 'choices' | 'min' | 'max'>;

function typeOK(r: Takes, v: unknown): boolean {
  switch (r.kind) {
    case 'bool':
      return typeof v === 'boolean';
    case 'int':
      return Number.isInteger(v);
    case 'number':
      return typeof v === 'number';
    case 'list':
      return Array.isArray(v) && v.every((x) => typeof x === 'string');
  }
  return typeof v === 'string';
}

/** Whether v, of r's type, is one of its choices or within its bounds. */
function inRange(r: Takes, v: unknown): boolean {
  if (r.kind === 'choice') return !!r.choices?.includes(v as string);
  if (r.kind === 'int' || r.kind === 'number') return (v as number) >= (r.min ?? -Infinity) && (v as number) <= (r.max ?? Infinity);
  return true;
}

const kindOK = (r: Takes, v: unknown) => typeOK(r, v) && inRange(r, v);

/** Whether the registry takes v for key (its kind, choices and bounds); true for a key it does not list. */
export const regTakes = (key: string, v: unknown): boolean => !Object.hasOwn(SETTINGS, key) || kindOK(SETTINGS[key as RegistryKey], v);

/** Refuses a value the registry does not take for key, as the live daemon does: another type names the field value, a wrong
 * choice or a number out of bounds names the key. */
export function checkConfig(key: string, value: unknown): void {
  if (!Object.hasOwn(SETTINGS, key)) return;
  const d: SettingDef = SETTINGS[key as RegistryKey];
  if (!typeOK(d, value)) throw invalidParams(`${key} takes a ${d.kind} value`, 'value');
  const range = d.choices?.join(', ') ?? `${d.min} to ${d.max ?? 'any'}`;
  if (!inRange(d, value)) throw invalidParams(`${key} takes ${range}`, key);
}

function set(k: Kept, p: Record<string, unknown>): string {
  const r = k.rows.find((x) => x.key === p.key);
  if (!r) throw unknownSetting(p.key);
  const { scope, target } = scopeOf(p);
  if (!r.scopes.includes(scope)) throw badRequest(`${r.key} is kept at ${r.scopes.join(' and ')}, not at ${scope}`, scope);
  const reset = p.reset === true;
  if (reset && p.value !== undefined) throw badRequest('give value or reset, not both', 'value');
  if (reset && r.key === 'update_channel') throw badRequest('update_channel has no default to go back to', 'reset');
  if (!reset && (p.value === undefined || p.value === null))
    throw badRequest("value is the setting's new value; reset puts back its default", 'value');
  if (!reset && !kindOK(r, p.value)) throw invalidParams(`${r.key} takes a ${r.kind} value`, 'value');
  if (scope === 'device') throw refused({ gate: 'app', reason: 'no Mac app that reads updates is open on this machine' });
  const at = k.rows.indexOf(r);
  if (r.key === 'look' && !reset && !lookIn(String(p.value))) throw badRequest(LOOK_RULE, 'value');
  const s = r.key === 'look' ? k.sessions.get(target) : undefined;
  if (s)
    s.settings.look = reset ? '' : String(p.value); // reset: the daemon gives one again
  else if (scope === 'cluster') {
    k.rows[at] = reset ? { ...r, value: r.default, differs: false } : { ...r, value: p.value, differs: !same(p.value, r.default) };
  } else if (reset) k.own.delete(ownKey(k, { scope, target }, r.key));
  else k.own.set(ownKey(k, { scope, target }, r.key), p.value);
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

/** Secret names, set times and whether kept for runs only, by `<agent>` (a helper's under its agent) or `workspace:<key>`; a value is
 * taken and dropped, as the live daemon never answers one. A name is one secret: keeping it in one mode drops it in the other. */
const secrets = new WeakMap<object, Map<string, { name: string; runs_only: boolean; set_at: string }[]>>();
const secretsOf = (sessions: Map<string, Session>) => {
  const all =
    secrets.get(sessions) ??
    new Map([['handline.term-build', [{ name: 'RUNWARE_API_KEY', runs_only: false, set_at: '2026-11-12T09:00:00Z' }]]]); // local-ref-ok
  secrets.set(sessions, all);
  return all;
};

/** One secret's place: whose, its name, and its mode. */
export type SecretAt = { target: string; name: string; runsOnly: boolean };

/** When `name` kept for `target` in that mode was set; undefined when it is not kept. */
export const keptAt = (sessions: Map<string, Session>, { target, name, runsOnly }: SecretAt): string | undefined =>
  secretsOf(sessions)
    .get(target)
    ?.find((s) => s.name === name && s.runs_only === runsOnly)?.set_at;

/** Keeps `name` for `target` as secret.set does, the same name in the other mode going. */
export function keepSecret(sessions: Map<string, Session>, { target, name, runsOnly }: SecretAt): void {
  const all = secretsOf(sessions);
  const mine = (all.get(target) ?? []).filter((s) => s.name !== name);
  all.set(target, [...mine, { name, runs_only: runsOnly, set_at: new Date().toISOString() }]);
}

/** Deletes `name` kept for `target`, in both modes. */
export function dropSecret(sessions: Map<string, Session>, { target, name }: Omit<SecretAt, 'runsOnly'>): void {
  const all = secretsOf(sessions);
  all.set(
    target,
    (all.get(target) ?? []).filter((s) => s.name !== name),
  );
}

/** Where a secret call keeps its secrets: a workspace's under `workspace:<name>`, the agent's (a helper's under its agent), or with
 * neither named the cluster's. */
function secretPlace(sessions: Map<string, Session>, p: Record<string, unknown>) {
  if (typeof p.workspace === 'string' && p.workspace)
    return { key: `workspace:${p.workspace}`, scope: 'workspace', target: p.workspace, whose: 'the workspace' };
  if (p.agent == null) return { key: 'cluster', scope: 'cluster', target: '', whose: 'every agent' };
  const agent = agentOf(sessions, String(p.agent ?? ''));
  return { key: agent, scope: 'agent', target: agent, whose: 'the agent' };
}

/** secret.mode: the kept secret of that name moves to the other mode, its value kept; already so is no change, and none kept is refused. */
function secretMode(sessions: Map<string, Session>, place: ReturnType<typeof secretPlace>, p: Record<string, unknown>): { value: unknown } {
  if (typeof p.runs_only !== 'boolean') throw badRequest("runs_only is true for runs only, false for the agents' sessions", 'runs_only');
  const name = String(p.name);
  const mine = secretsOf(sessions).get(place.key) ?? [];
  if (!mine.some((s) => s.name === name)) throw refused({ gate: 'state', reason: `${name} is not kept for ${place.whose}: keep it first` });
  if (!mine.some((s) => s.name === name && s.runs_only === p.runs_only) || mine.filter((s) => s.name === name).length > 1)
    keepSecret(sessions, { target: place.key, name, runsOnly: p.runs_only });
  const said = p.runs_only ? `${name} is kept for ${place.whose}'s runs only` : `${name} reaches ${place.whose}'s sessions`;
  return { value: { accepted: true, said } };
}

function secretCall(host: { sessions: Map<string, Session> }, method: string, p: Record<string, unknown>): { value: unknown } | null {
  if (!['secrets.list', 'secret.set', 'secret.remove', 'secret.mode'].includes(method)) return null;
  const all = secretsOf(host.sessions);
  const place = secretPlace(host.sessions, p);
  if (method === 'secret.mode') return secretMode(host.sessions, place, p);
  const runsOnly = p.runs_only === true;
  const mine = all.get(place.key) ?? [];
  if (method === 'secrets.list') return { value: { secrets: mine.map((s) => ({ ...s, scope: place.scope, target: place.target })) } };
  if (method === 'secret.set') keepSecret(host.sessions, { target: place.key, name: String(p.name), runsOnly });
  else
    all.set(
      place.key,
      mine.filter((s) => s.name !== p.name || s.runs_only !== runsOnly),
    );
  return { value: { accepted: true, said: `${String(p.name)} ${method === 'secret.set' ? 'saved' : 'removed'}` } };
}

/** The answer to a registry read or write; null for any other method. */
/** Whether the registry's rows list key. */
export const regKnows = (key: string) => seed().some((r) => r.key === key);

/** What key goes back to on a reset, where the registry's rows list it. */
export const regDefault = (key: string): unknown => seed().find((r) => r.key === key)?.default;

export function settingsRegCall(host: Host, method: string, p: Record<string, unknown>): { value: unknown } | null {
  const secret = secretCall(host, method, p);
  if (secret) return secret;
  if (method === 'spend.week') return { value: spend(Math.floor(Date.now() / 1000) - 3 * 86400) };
  if (method !== 'settings.list' && method !== 'setting.set') return null;
  const k = kept.get(host) ?? { rows: seed(), own: seedOwn(), sessions: host.sessions, rules: host.rules, admin: host.admin };
  kept.set(host, k);
  if (method === 'setting.set') return { value: { accepted: true, said: set(k, p) } };
  const where = scopeOf(p);
  const settings = k.rows.filter((r) => r.scopes.includes(where.scope)).map((r) => at(k, r, where));
  return { value: { ...where, settings } };
}
