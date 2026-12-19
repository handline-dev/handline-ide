import type { Workspace } from '@handline/client';
import { describe, expect, it } from 'vitest';
import { agentGroups } from '#src/settings/data/deviceAgents.ts';

const workspaces = [
  { key: 'w1', name: 'site', lead: 'a-1' },
  { key: 'w2', name: 'shop', lead: 'a-4' },
] as Workspace[];
const agents = [
  { key: 'a-1', name: 'lead', workspace: 'w1' },
  { key: 'a-2', name: 'api', workspace: 'w1' },
  { key: 'a-3', name: 'api-2', workspace: 'w1', hired_from: 'a-2' },
  { key: 'a-5', name: 'api-3', workspace: 'w1', hired_from: 'a-2' },
  { key: 'a-4', name: 'lead', workspace: 'w2' },
];
const cpu = (pcts: Record<string, number>) => new Map(Object.entries(pcts).map(([k, cpu_pct]) => [k, { cpu_pct, rss_bytes: 1 }]));
const groups = (
  pcts: Record<string, number>,
  { held = null, keys = agents.map((a) => a.key) }: { held?: string[] | null; keys?: string[] } = {},
) =>
  agentGroups({
    directory: { agents, workspaces },
    keys,
    use: cpu(pcts),
    nameOf: (key) => agents.find((a) => a.key === key)?.name ?? 'a removed agent',
    held,
  });
const names = (gs: ReturnType<typeof groups>) =>
  gs.map((g) => [g.workspace?.name ?? null, g.rows.map((r) => [r.name, ...r.helpers.map((h) => h.name)].join(' > '))]);

describe("a device's agents", () => {
  it('stand under their workspace by total CPU, each helper under its agent, and no reading last', () => {
    const gs = groups({ 'a-1': 50, 'a-2': 1, 'a-3': 20, 'a-5': 40 });
    expect(names(gs)).toEqual([
      ['site', ['api > api-3 > api-2', 'lead']],
      ['shop', ['lead']],
    ]);
    expect(gs[0]?.running).toBe(4);
    expect(gs[0]?.rows[0]?.total).toEqual({ cpu_pct: 61, rss_bytes: 3 });
    expect(gs[1]?.rows[0]?.total).toBeUndefined();
  });

  it('show an agent that does not run here only to hold its helpers', () => {
    const [site] = groups({ 'a-3': 20 }, { keys: ['a-3'] });
    expect(site?.running).toBe(1);
    expect(site?.rows.map((r) => [r.name, r.running, r.helpers.length])).toEqual([['api', false, 1]]);
  });

  it('keep a held order through a new reading, a new agent after them', () => {
    const held = ['a-1', 'a-2', 'a-3'];
    expect(names(groups({ 'a-1': 0, 'a-2': 50, 'a-3': 1, 'a-5': 90 }, { held }))[0]).toEqual(['site', ['lead', 'api > api-2 > api-3']]);
  });

  it('come last when no list holds them', () => {
    expect(names(groups({}, { keys: ['a-9', 'a-4'] }))).toEqual([
      ['shop', ['lead']],
      [null, ['a removed agent']],
    ]);
  });
});
