import { describe, expect, it } from 'vitest';
import type { AgentView, RequestsViewRow, Workspace } from '@handline/client';
import { newestOf, townOf } from '#src/town/model.ts';
import { awayHouse, bareHouse, chatIn } from '#src/town/awayKeys.ts';

const agent = ({ key, name, workspace, state = 'idle' }: { key: string; name: string; workspace: string; state?: string }) =>
  ({ key, name, workspace, state, status: null, task: null, doing: null }) as unknown as AgentView;
const ws = (key: string, name: string, lead: string | null) =>
  ({ key, name, folder: '', folders: [], added_folders: [], lead }) as unknown as Workspace;
const ask = (task: number, agent: string | null, workspace: string | null) =>
  ({ task, title: `T${task}`, kind: 'decide', agent, workspace }) as RequestsViewRow;

describe('townOf', () => {
  it("puts each agent in its workspace's house, with the daemon's count of the founder's turn there", () => {
    const t = townOf({
      workspaces: [ws('w1', 'core', 'a1'), ws('w2', 'web', null)],
      agents: [agent({ key: 'a1', name: 'lead', workspace: 'w1' }), agent({ key: 'a2', name: 'ui', workspace: 'w2' })],
      // ui asks on a task of core's: the daemon counts it in core, though ui works in web.
      turn: [ask(1, 'a1', 'w1'), ask(2, 'ui', 'w1'), ask(3, null, null)],
      counts: { w1: 2 },
    });
    expect(t.houses.map((h) => [h.name, h.lead?.name ?? null, h.people.map((p) => p.name), h.turn])).toEqual([
      ['core', 'lead', ['lead'], 2],
      ['web', null, ['ui'], 0],
    ]);
  });

  it('keeps the agents of no workspace apart, for the HQ', () => {
    const t = townOf({
      workspaces: [ws('w1', 'core', 'a1')],
      agents: [agent({ key: 'a1', name: 'lead', workspace: 'w1' }), agent({ key: 'a2', name: 'solo', workspace: '' })],
      turn: [],
      counts: {},
    });
    expect(t.houses[0].people.map((p) => p.name)).toEqual(['lead']);
    expect(t.loose.map((p) => [p.name, p.team])).toEqual([['solo', '']]);
  });

  it('knows the task each one holds, and why one on hold or stopped waits', () => {
    const status = (state: string, reason: string, text: string) => ({ state, reason, text, until: null, since: '', tasks: [] });
    const on = (key: string, more: object) => ({ ...agent({ key, name: key, workspace: 'w' }), ...more });
    const t = townOf({
      workspaces: [ws('w', 'core', null)],
      agents: [
        on('a', {
          state: 'running',
          task: { id: 7, title: 'Plan the notes' },
          steps: { done: 3, total: 7 },
          doing: { text: 'Bash runs the tests', at: '' },
        }),
        on('b', { status: status('waiting', 'wall', 'usage limit, back at 14:00') }),
        on('c', { status: status('stopped', 'stalled', 'Start failed') }),
        on('d', { status: status('off', '', '') }),
      ],
      turn: [],
      counts: {},
    });
    expect(t.houses[0].people.map((p) => [p.key, p.activity, p.doing, p.task, p.steps, p.why])).toEqual([
      // The task's title names the work, over the tool call of the moment; its steps come with the list.
      ['a', 'working', 'Plan the notes', 7, { done: 3, total: 7 }, null],
      ['b', 'held', null, null, null, 'Usage limit, back at 14:00'],
      ['c', 'error', null, null, null, 'Start failed'],
      // With no session it rests; its prompt cache alone says whether it stays at its desk.
      ['d', 'resting', null, null, null, null],
    ]);
  });

  it("carries what a person's card says: its team, role, model, effort and context use", () => {
    const more = { role: ' Reviews every change before it lands ', model: 'sonnet', effort: 'high', ctx_pct: 25 };
    const t = townOf({
      workspaces: [ws('w', 'core', null)],
      agents: [{ ...agent({ key: 'a', name: 'reviewer', workspace: 'w' }), ...more }, agent({ key: 'b', name: 'ui', workspace: 'w' })],
      turn: [],
      counts: {},
    });
    const [a, b] = t.houses[0].people;
    expect([a.team, a.role, a.model, a.effort, a.ctx]).toEqual(['core', 'Reviews every change before it lands', 'sonnet', 'high', 25]);
    // What the daemon does not say stays empty, so the card leaves the line out.
    expect([b.team, b.role, b.model, b.effort, b.ctx]).toEqual(['core', '', null, null, null]);
  });

  it('knows whose prompt cache still holds its conversation, at the time it is asked', () => {
    const now = Date.parse('2026-01-01T12:00:00Z');
    const until = (key: string, at: string | null) => ({ ...agent({ key, name: key, workspace: 'w' }), cache_until: at });
    const t = townOf({
      workspaces: [ws('w', 'core', null)],
      agents: [until('a', '2026-01-01T12:04:00Z'), until('b', '2026-01-01T11:59:00Z'), until('c', null)],
      turn: [],
      counts: {},
      now,
    });
    expect(t.houses[0].people.map((p) => [p.key, p.cached])).toEqual([
      ['a', true],
      ['b', false],
      ['c', false],
    ]);
  });

  it('counts one resting at its prompt while its subagents or background commands run as working', () => {
    const jobs = (key: string, ...kinds: string[]) =>
      ({ ...agent({ key, name: key, workspace: 'w' }), background: kinds.map((kind) => ({ kind })) }) as AgentView;
    const t = townOf({
      workspaces: [ws('w', 'core', null)],
      agents: [jobs('a', 'subagent'), jobs('b', 'shell'), jobs('c', 'monitor'), jobs('d')],
      turn: [],
      counts: {},
    });
    // A Monitor watch only waits.
    expect(t.houses[0].people.map((p) => [p.key, p.activity])).toEqual([
      ['a', 'working'],
      ['b', 'working'],
      ['c', 'resting'],
      ['d', 'resting'],
    ]);
  });

  it('counts one whose session is starting as working', () => {
    const t = townOf({
      workspaces: [ws('w', 'core', null)],
      agents: [agent({ key: 'a', name: 'a', workspace: 'w', state: 'starting' })],
      turn: [],
      counts: {},
    });
    expect([t.houses[0].people[0].activity, t.houses[0].working]).toEqual(['waking', 1]);
  });

  it('gives an agent its temps at work on a task, and shows it working while they do', () => {
    const temp = (key: string, more: object) => ({ ...agent({ key, name: key, workspace: '' }), hired_from: 'a', ...more }) as AgentView;
    const t = townOf({
      workspaces: [ws('w', 'core', null)],
      agents: [agent({ key: 'a', name: 'a', workspace: 'w' })],
      turn: [],
      counts: {},
      seats: [
        temp('a-2', { state: 'running', task: { id: 7 } }),
        temp('a-3', { state: 'running' }),
        temp('a-4', { state: 'idle', task: { id: 8 } }),
      ],
    });
    const [a] = t.houses[0].people;
    expect([a.activity, a.motion, a.helpers?.map((h) => h.key)]).toEqual(['working', 'running', ['a-2']]);
    expect([a.helper, a.helpers?.map((h) => h.helper)]).toEqual([undefined, [true]]);
  });

  it('does not seat a temp held at the usage limit at a laptop, nor lift its resting agent to working', () => {
    const held = {
      ...agent({ key: 'a-2', name: 'a-2', workspace: '' }),
      hired_from: 'a',
      state: 'idle',
      task: { id: 7 },
      status: { state: 'waiting', reason: 'wall', text: '', until: null, since: '', tasks: [] },
    } as unknown as AgentView;
    const t = townOf({
      workspaces: [ws('w', 'core', null)],
      agents: [agent({ key: 'a', name: 'a', workspace: 'w' })],
      turn: [],
      counts: {},
      seats: [held],
    });
    const [a] = t.houses[0].people;
    expect([a.activity, a.helpers]).toEqual(['resting', undefined]);
  });
});

describe('newestOf', () => {
  /** The office core at a context percent: a with its temp a-2, and v of web, who asks and so stands by its door. */
  const core = (ctx_pct: number) =>
    townOf({
      workspaces: [ws('w', 'core', null), ws('w2', 'web', null)],
      agents: [
        { ...agent({ key: 'a', name: 'a', workspace: 'w' }), ctx_pct },
        { ...agent({ key: 'v', name: 'v', workspace: 'w2' }), ctx_pct },
      ],
      turn: [ask(1, 'v', 'w2')],
      counts: {},
      seats: [
        { ...agent({ key: 'a-2', name: 'a-2', workspace: '', state: 'running' }), hired_from: 'a', task: { id: 7 }, ctx_pct } as AgentView,
      ],
    }).houses[0];
  const [drawn, now] = [core(10), core(60)];
  const placed = [drawn.people[0], ...(drawn.people[0].helpers ?? []), ...(drawn.visitors ?? [])];

  it('gives one of the office, a temp and a visitor by the door as the newest data has them', () => {
    expect(placed.map((p) => [p.key, p.ctx, newestOf(now, p).ctx])).toEqual([
      ['a', 10, 60],
      ['a-2', 10, 60],
      ['v', 10, 60],
    ]);
  });

  it('gives one gone since as it was drawn', () => {
    expect(newestOf({ ...now, people: [] }, placed[1])).toBe(placed[1]);
  });
});

describe('a joined cluster in the town', () => {
  it('names its houses and people with the cluster, and back as the cluster names them', () => {
    const [home] = townOf({
      workspaces: [ws('shop', 'shop', 'a1')],
      agents: [agent({ key: 'a1', name: 'lead', workspace: 'shop' })],
      turn: [ask(4, 'a1', 'shop')],
      counts: { shop: 1 },
    }).houses;
    const away = awayHouse(home, 'c9');
    expect([away.key, away.lead?.key, away.turn, away.cluster]).toEqual(['@c9/shop', '@c9/a1', 1, 'c9']);
    expect(away.lead).toBe(away.people[0]);
    const bare = bareHouse(away);
    expect([bare.key, bare.lead?.key, bare.cluster]).toEqual(['shop', 'a1', undefined]);
    expect(bareHouse(home)).toBe(home);
    expect([chatIn('@c9/a1'), chatIn('a1')]).toEqual(['@c9/chat:a1', 'chat:a1']);
  });
});
