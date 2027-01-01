import type { Methods, Node, Workspace } from '@handline/client';
import { describe, expect, it } from 'vitest';
import { agentGroups } from '#src/settings/data/deviceAgents.ts';
import { deviceSelectionChoices, selectableAgents } from '#src/settings/data/deviceSelection.ts';
import { finishMoveInBatch, moveBatchFailureText, type MoveBatch } from '#src/settings/data/agentMoveBatches.ts';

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

describe('device selection', () => {
  const node = (id: string, { online = true } = {}) => ({ id, name: id, online, person: 'p1' }) as Node;
  const places = ({ can_move, reason = null }: { can_move: boolean; reason?: string | null }) =>
    ({
      current: 'here',
      chosen: true,
      automatic: 'here',
      can_move,
      places: [
        { node: 'here', shared: false, logged_in: true, unavailable_reason: null },
        { node: 'there', shared: false, logged_in: !reason, unavailable_reason: reason },
        { node: 'offline', shared: false, logged_in: true, unavailable_reason: null },
      ],
    }) as Methods['agent.places']['result'];
  const reads = new Map([
    ['one', places({ can_move: true })],
    ['two', places({ can_move: true, reason: 'Not logged in to Codex' })],
    ['other', places({ can_move: false })],
  ]);

  it('selects only agents the person can move and ignores missing reads', () => {
    expect(selectableAgents(['one', 'two', 'other', 'missing'], reads)).toEqual(['one', 'two']);
  });

  it('counts eligible agents per device and keeps the reason for the rest', () => {
    const choices = deviceSelectionChoices({
      selected: ['one', 'two'],
      places: reads,
      nodes: [node('here'), node('there'), node('offline', { online: false })],
      me: 'p1',
      current: 'here',
    });
    expect(choices.map((row) => row.choice.to)).toEqual(['automatic', 'there', 'offline']);
    expect(choices[1]).toMatchObject({
      agents: ['one'],
      detail: 'Moves 1 of 2 · Not logged in to Codex',
      refused: [{ agent: 'two', reason: 'Not logged in to Codex' }],
    });
    expect(choices[2]?.choice.unavailable).toBe('Offline');
  });

  it('shows the login key only for a device refused because login is missing', () => {
    for (const [reason, loginMissing] of [
      ['Not logged in', true],
      ['No copy of the workspace', false],
    ] as const) {
      const choices = deviceSelectionChoices({
        selected: ['one'],
        places: new Map([['one', places({ can_move: true, reason })]]),
        nodes: [node('here'), node('there'), node('offline', { online: false })],
        me: 'p1',
        current: 'here',
      });
      expect(choices.find((row) => row.choice.to === 'there')?.choice.loginMissing).toBe(loginMissing);
      expect(choices.find((row) => row.choice.to === 'offline')?.choice.loginMissing).toBe(false);
    }
  });
});

it('keeps failures as they arrive and separates batches', () => {
  const batch: MoveBatch = { id: 1, daemon: 'one', total: 3, pending: 3, actions: {}, failures: {} };
  const other: MoveBatch = { ...batch, id: 2 };
  const first = finishMoveInBatch(batch, 'one', { name: 'One', reason: 'Offline' });
  const second = finishMoveInBatch(first, 'two', { name: 'Two', reason: 'Not logged in' });
  expect(Object.values(first.failures)).toEqual([{ name: 'One', reason: 'Offline' }]);
  expect(Object.values(second.failures)).toEqual([
    { name: 'One', reason: 'Offline' },
    { name: 'Two', reason: 'Not logged in' },
  ]);
  expect(moveBatchFailureText(first)).toBe('1 of 3 did not move: One: Offline');
  expect(moveBatchFailureText(second)).toBe('2 of 3 did not move: One: Offline\nTwo: Not logged in');
  expect(other.failures).toEqual({});
});
