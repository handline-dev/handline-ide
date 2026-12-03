// The fake daemon's settings registry: settings.list at the cluster scope over a fixed set of rows, setting.set on them, and
// spend.week; enough for the Agent defaults screen and Cmd-K.
import type { Methods } from '@handline/contract';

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
  item({ key: 'model', label: 'Model', group: 'Cost', kind: 'text', value: 'opus', differ: ['a2', 'a3', 'a4'] }),
  item({
    key: 'effort',
    label: 'Effort',
    group: 'Cost',
    kind: 'choice',
    choices: ['low', 'medium', 'high', 'xhigh', 'max'],
    value: 'high',
    differ: ['a1', 'a2', 'a3', 'a4', 'a5'],
  }),
  item({ key: 'context_k', label: 'Context limit', group: 'Cost', kind: 'int', min: 1, value: 300, differ: ['a2', 'a3', 'a4'] }),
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
    differ: ['a2'],
  }),
  item({ key: 'park_timeout_s', label: 'Idle close', group: 'Sessions', kind: 'int', min: 0, value: 600 }),
];

const kept = new WeakMap<object, Item[]>();

function spend(since: number): Methods['spend.week']['result'] {
  return {
    since,
    usd: 3104.2,
    by_model: [
      { model: 'opus', usd: 2762.7, share: 0.89 },
      { model: 'sonnet', usd: 279.4, share: 0.09 },
      { model: 'haiku', usd: 62.1, share: 0.02 },
    ],
    agents: [],
  };
}

/** The answer to a registry read or write; null for any other method. */
export function settingsRegCall(host: object, method: string, p: Record<string, unknown>): { value: unknown } | null {
  if (method === 'spend.week') return { value: spend(Math.floor(Date.now() / 1000) - 3 * 86400) };
  if (method !== 'settings.list' && method !== 'setting.set') return null;
  const rows = kept.get(host) ?? seed();
  kept.set(host, rows);
  if (method === 'settings.list') return { value: { scope: 'cluster', target: '', settings: rows } };
  const at = rows.findIndex((r) => r.key === p.key);
  if (at >= 0)
    rows[at] = p.reset ? { ...rows[at], value: rows[at].default, differs: false } : { ...rows[at], value: p.value, differs: true };
  return { value: rows[at] ?? null };
}
