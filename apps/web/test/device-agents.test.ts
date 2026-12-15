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
  { key: 'a-4', name: 'lead', workspace: 'w2' },
];
const cpu = (pcts: Record<string, number>) => new Map(Object.entries(pcts).map(([k, cpu_pct]) => [k, { cpu_pct, rss_bytes: 1 }]));
const groups = (pcts: Record<string, number>, held: string[] | null = null, keys = ['a-4', 'a-1', 'a-2', 'a-3']) =>
  agentGroups({ directory: { agents, workspaces }, keys, use: cpu(pcts), nameOf: () => 'a removed agent', held }).map((g) => [
    g.workspace?.name ?? null,
    g.rows.map((r) => r.name),
  ]);

describe("a device's agents", () => {
  it('stand under their workspace by their own names, the highest CPU first and no reading last', () => {
    expect(groups({ 'a-1': 0, 'a-3': 90, 'a-4': 5 })).toEqual([
      ['site', ['api-2', 'lead', 'api']],
      ['shop', ['lead']],
    ]);
  });

  it('keep a held order through a new reading, a new agent after them', () => {
    expect(groups({ 'a-1': 0, 'a-2': 50, 'a-3': 90 }, ['a-1', 'a-2'])[0]).toEqual(['site', ['lead', 'api', 'api-2']]);
  });

  it('come last when no list holds them', () => {
    expect(groups({}, null, ['a-9', 'a-4'])).toEqual([
      ['shop', ['lead']],
      [null, ['a removed agent']],
    ]);
  });
});
