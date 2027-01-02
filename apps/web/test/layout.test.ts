import { describe, expect, it } from 'vitest';
import {
  canSplit,
  closedBy,
  emptyPane,
  findPane,
  initial,
  neighbourOf,
  pane,
  panes,
  minOf,
  pickInto,
  reduce,
  reopen,
  shownRatio,
  whereTo,
  withRoom,
  type Action,
  type Node,
  type Pane,
} from '#src/layout/tree.ts';
import { zoneAt } from '#src/ui/dnd.tsx';
import { isTab, runningForUrl } from '#src/layout/webFrom.ts';

/** A layout on a Chat tab, as a sidebar pick leaves it. */
const initialChat = () => initial('chat', 'Chat');
const run = (root: Node, ...actions: Action[]) => actions.reduce(reduce, root);
const only = (root: Node) => root as Pane;
const titles = (p: Pane | undefined) => p?.tabs.map((t) => t.title);
const open = (pane: string, title: string, index?: number): Action => ({
  type: 'open',
  opens: title.toLowerCase(),
  title,
  to: { pane, index },
});

describe('layout tree', () => {
  it('keeps recorded listener identity across tabs and history', () => {
    const p = only(initialChat());
    const first = { node: 'n1', id: 'n1/123.456', address: '0.0.0.0', port: 8080 };
    const second = { ...first, node: 'n2', id: 'n2/123.456' };
    const opens = 'web:http://localhost:8080/';
    expect(runningForUrl(first, 'http://localhost:8080/path')).toEqual(first);
    expect(runningForUrl(first, 'http://localhost:8081/')).toBeUndefined();
    expect(runningForUrl(first, 'https://example.com/')).toBeUndefined();
    expect(runningForUrl({ ...first, port: 80 }, 'http://localhost/path')).toEqual({ ...first, port: 80 });
    const one = only(run(p, { type: 'open', opens, title: 'Web', running: first, to: { pane: p.id } }));
    const tab = one.tabs.find((t) => t.running)!;
    expect(isTab(tab, { opens, running: first })).toBe(true);
    expect(isTab(tab, { opens, running: second })).toBe(false);
    expect(isTab(tab, { opens, from: null })).toBe(false);
    const ordinary = only(run(one, { type: 'show', opens, title: 'Web', id: tab.id }));
    expect(ordinary.tabs.find((t) => t.id === tab.id)?.running).toBeUndefined();
    const cleared = only(run(one, { type: 'clearRunning', pane: p.id, tab: tab.id }));
    expect(cleared.tabs.find((t) => t.id === tab.id)?.running).toBeUndefined();
    const next = only(run(one, { type: 'navigate', pane: p.id, opens: 'tasks', title: 'Tasks' }));
    const back = only(run(next, { type: 'step', pane: p.id, tab: next.active, by: -1 }));
    expect(back.tabs.find((t) => t.id === back.active)?.running).toEqual(first);
  });
  it('starts on an Empty tab; every tab closes, the last one leaving an Empty tab', () => {
    expect(titles(only(initial()))).toEqual(['New tab']);
    const root = only(initialChat());
    const closed = reduce(root, { type: 'closeTab', pane: root.id, tab: root.tabs[0].id });
    expect(titles(only(closed))).toEqual(['New tab']);
  });

  it('navigates the shown tab in place, as a browser tab follows a link', () => {
    const p = only(initialChat());
    const tasks = open(p.id, 'Tasks');
    const root = only(run(p, tasks, { type: 'navigate', pane: p.id, opens: 'chat:a5', title: 'Chat' }));
    expect(root.tabs.map((t) => t.opens)).toEqual(['chat', 'chat:a5']);
    expect(root.active).toBe(root.tabs[1].id);
    const again = only(run(p, tasks));
    expect(root.tabs[1].id).not.toBe(again.tabs[1].id);
  });

  it('steps a tab back and forward through the pages it showed, keeping the tab of each page, and a new page drops the forward ones', () => {
    const p = only(initialChat());
    const first = p.tabs[0];
    const go = (n: Node, opens: string) => run(n, { type: 'navigate', pane: p.id, opens, title: opens });
    const step = (n: Node, by: -1 | 1) => only(run(n, { type: 'step', pane: p.id, tab: only(n).active, by }));
    const two = go(go(p, 'tasks'), 'requests');
    const back = step(step(two, -1), -1);
    expect(back.tabs[0]).toEqual({
      ...first,
      ahead: [expect.objectContaining({ opens: 'tasks' }), expect.objectContaining({ opens: 'requests' })],
    });
    expect(step(back, -1)).toEqual(back);
    const forward = step(back, 1);
    expect(forward.tabs[0].opens).toBe('tasks');
    expect(forward.tabs[0].past).toEqual([first]);
    expect(only(go(forward, 'usage')).tabs[0].ahead).toBeUndefined();
  });

  it('a row chosen in a list is a page of the same tab, which Back leaves for the list and Forward opens again', () => {
    const p = only(run(emptyPane(), { type: 'show', opens: 'requests', title: 'Requests' }));
    const tab = p.active;
    const choose = (n: Node, opens: string) => only(run(n, { type: 'choose', pane: p.id, tab, opens, title: 'Requests' }));
    const step = (n: Node, by: -1 | 1) => only(run(n, { type: 'step', pane: p.id, tab, by }));
    const row = choose(p, 'requests/turn:task:1');
    expect(choose(row, 'requests/turn:task:1')).toEqual(row);
    const list = step(row, -1);
    expect(list.tabs[0]).toMatchObject({ id: tab, opens: 'requests' });
    expect(step(list, -1)).toEqual(list);
    expect(step(list, 1)).toEqual(row);
    expect(choose(list, 'requests/turn:task:2').tabs[0].ahead).toBeUndefined();
  });

  it('a new shell takes the place of the one that ended: no page Back returns to, the pages behind it kept', () => {
    const p = only(run(emptyPane(), { type: 'show', opens: 'requests', title: 'Requests' }));
    const to = { type: 'choose', pane: p.id, tab: p.active, title: 'Terminal' } as const;
    const ended = only(run(p, { ...to, opens: 'shell:%1' }));
    const again = only(run(ended, { ...to, opens: 'shell:%2', replace: true }));
    expect(again.tabs[0]).toEqual({ ...ended.tabs[0], opens: 'shell:%2' });
  });

  it('a tab the other mode moved to another row comes back on it, the row it was on a Back away', () => {
    const p = only(run(emptyPane(), { type: 'show', opens: 'requests', title: 'Requests' }));
    const show = (n: Node, opens: string) => only(run(n, { type: 'show', opens, title: 'Requests', id: p.active }));
    const row = show(p, 'requests/turn:task:1');
    expect(show(row, 'requests/turn:task:1')).toEqual(row);
    expect(only(run(row, { type: 'step', pane: p.id, tab: p.active, by: -1 })).tabs[0]).toMatchObject({ id: p.active, opens: 'requests' });
  });

  it('what an Empty tab becomes has no page behind it', () => {
    const p = emptyPane();
    const root = only(run(p, { type: 'choose', pane: p.id, tab: p.active, opens: 'tasks', title: 'Tasks' }));
    expect(root.tabs[0]).toEqual({ id: p.active, opens: 'tasks', title: 'Tasks' });
  });

  it('splits a pane with an Empty one, which + or a drop replaces', () => {
    const p = only(initialChat());
    let root = run(p, { type: 'split', pane: p.id, edge: 'right' });
    const [, right] = panes(root);
    expect(titles(right)).toEqual(['New tab']);
    root = run(root, open(right.id, 'Tasks'));
    expect(titles(findPane(root, right.id))).toEqual(['Tasks']);
  });

  it('closing the last tab of a split-off pane closes the pane', () => {
    const p = only(initialChat());
    let root = run(p, { type: 'split', pane: p.id, edge: 'down' });
    const right = panes(root)[1];
    root = run(root, { type: 'closeTab', pane: right.id, tab: right.tabs[0].id });
    expect(root.kind).toBe('pane');
  });

  it('a closed tab returns to the tab it was opened from until another is shown, else to its neighbour', () => {
    const p = only(initialChat());
    const chat = p.tabs[0].id;
    let root = run(p, open(p.id, 'A'), open(p.id, 'B'), { type: 'select', pane: p.id, tab: chat }, open(p.id, 'C'));
    root = run(root, { type: 'closeTab', pane: p.id, tab: only(root).active });
    expect(only(root).active).toBe(chat);
    const [, a, b] = only(root).tabs;
    root = run(root, { type: 'select', pane: p.id, tab: b.id }, { type: 'select', pane: p.id, tab: a.id });
    root = run(root, { type: 'closeTab', pane: p.id, tab: a.id });
    expect(only(root).active).toBe(b.id);
    root = run(root, { type: 'closeTab', pane: p.id, tab: b.id });
    expect(only(root).active).toBe(chat);
  });

  it('a closed pane hands the focus to the one beside it', () => {
    const p = only(initialChat());
    const root = run(p, { type: 'split', pane: p.id, edge: 'right' });
    const right = panes(root)[1];
    const three = run(root, { type: 'split', pane: right.id, edge: 'down' });
    const [, top, bottom] = panes(three);
    expect(neighbourOf(three, bottom.id)?.id).toBe(top.id);
    expect(neighbourOf(three, p.id)?.id).toBe(top.id);
  });

  it('opens at an index, and reorders within a bar', () => {
    const p = only(initialChat());
    let root = run(p, open(p.id, 'A'), open(p.id, 'B'), open(p.id, 'C', 1));
    expect(titles(only(root))).toEqual(['Chat', 'C', 'A', 'B']);
    const b = only(root).tabs[3];
    root = run(root, { type: 'move', from: p.id, tab: b.id, to: { pane: p.id, index: 1 } });
    expect(titles(only(root))).toEqual(['Chat', 'B', 'C', 'A']);
  });

  it('merges a tab into another pane, closing the emptied source', () => {
    const p = only(initialChat());
    let root = run(p, { type: 'split', pane: p.id, edge: 'right' });
    const right = panes(root)[1];
    root = run(root, open(right.id, 'Tasks'));
    const tasks = findPane(root, right.id)!.tabs[0];
    root = run(root, { type: 'move', from: right.id, tab: tasks.id, to: { pane: p.id, index: 1 } });
    expect(root.kind).toBe('pane');
    expect(titles(only(root))).toEqual(['Chat', 'Tasks']);
    expect(only(root).active).toBe(tasks.id);
  });

  it('drops a tab at an edge: a new pane on that side', () => {
    const p = only(initialChat());
    let root = run(p, open(p.id, 'Tasks'));
    const tasks = only(root).tabs[1];
    root = run(root, { type: 'move', from: p.id, tab: tasks.id, to: { pane: p.id, edge: 'left' } });
    expect(root.kind === 'split' && root.axis).toBe('x');
    expect(panes(root).map(titles)).toEqual([['Tasks'], ['Chat']]);
  });

  it('moves several tabs together, in their bar order, showing the one named', () => {
    const p = only(initialChat());
    let root = run(p, open(p.id, 'A'), open(p.id, 'B'), open(p.id, 'C'), open(p.id, 'D'));
    const [, a, , c, d] = only(root).tabs;
    root = run(root, { type: 'move', from: p.id, tab: a.id, tabs: [d.id, a.id], to: { pane: p.id, index: 1 } });
    expect(titles(only(root))).toEqual(['Chat', 'A', 'D', 'B', 'C']);
    root = run(root, { type: 'move', from: p.id, tab: c.id, tabs: [a.id, c.id, d.id], to: { pane: p.id, edge: 'right' } });
    expect(panes(root).map(titles)).toEqual([
      ['Chat', 'B'],
      ['A', 'D', 'C'],
    ]);
    const right = panes(root)[1];
    expect(right.active).toBe(c.id);
    root = run(root, { type: 'move', from: right.id, tab: a.id, tabs: right.tabs.map((t) => t.id), to: { pane: p.id, index: 1 } });
    expect(root.kind).toBe('pane');
    expect(titles(only(root))).toEqual(['Chat', 'A', 'D', 'C', 'B']);
    expect(only(root).active).toBe(a.id);
  });

  it('moves a group into a bar with an Empty tab in one piece', () => {
    const p = only(initialChat());
    let root = run(p, open(p.id, 'A'), open(p.id, 'B'), { type: 'split', pane: p.id, edge: 'right' });
    const right = panes(root)[1];
    root = run(root, open(right.id, 'C'));
    root = run(root, { type: 'split', pane: right.id, edge: 'down' });
    const low = panes(root)[2];
    const [, a, b] = findPane(root, p.id)!.tabs;
    root = run(root, { type: 'move', from: p.id, tab: b.id, tabs: [a.id, b.id], to: { pane: low.id, index: 1 } });
    expect(titles(findPane(root, low.id))).toEqual(['A', 'B']);
    expect(findPane(root, low.id)!.active).toBe(b.id);
  });

  it('will not split a pane off itself with its only tab', () => {
    const p = only(initialChat());
    let root = run(p, { type: 'split', pane: p.id, edge: 'right' });
    const right = panes(root)[1];
    root = run(root, open(right.id, 'Tasks'));
    const before = root;
    const tasks = findPane(root, right.id)!.tabs[0];
    expect(run(root, { type: 'move', from: right.id, tab: tasks.id, to: { pane: right.id, edge: 'down' } })).toBe(before);
    const moved = run(root, { type: 'move', from: p.id, tab: p.tabs[0].id, to: { pane: right.id } });
    expect(panes(moved).map(titles)).toEqual([['Tasks', 'Chat']]);
  });

  it('opens a dragged-in thing (a sidebar agent) at an edge', () => {
    const p = only(initialChat());
    const root = run(p, { type: 'open', opens: 'agent', title: 'handline', to: { pane: p.id, edge: 'down' } });
    expect(root.kind === 'split' && root.axis).toBe('y');
    expect(panes(root).map(titles)).toEqual([['Chat'], ['handline']]);
  });

  it("draws a split no tighter than each side's minimum", () => {
    const min = { w: 320, h: 200 };
    const p = only(initialChat());
    let root = run(p, { type: 'split', pane: p.id, edge: 'right' });
    const right = panes(root)[1].id;
    root = run(root, { type: 'split', pane: right, edge: 'right' });
    expect(minOf(root, min)).toEqual({ w: 962, h: 200 });
    if (root.kind !== 'split') throw new Error('split');
    expect(shownRatio({ ...root, ratio: 0.9 }, 1200, min)).toBeCloseTo(1 - 641 / 1200);
    expect(shownRatio({ ...root, ratio: 0.05 }, 1200, min)).toBeCloseTo(320 / 1200);
    expect(shownRatio({ ...root, ratio: 0.4 }, 1200, min)).toBe(0.4);
    // No room for both: the sides share it by their minimums.
    expect(shownRatio({ ...root, ratio: 0.5 }, 600, min)).toBeCloseTo(320 / 961);
  });

  it('splits only where both panes keep the minimum', () => {
    const min = { w: 320, h: 200 };
    expect(canSplit({ w: 640, h: 400 }, 'right', min)).toBe(false);
    expect(canSplit({ w: 641, h: 400 }, 'left', min)).toBe(true);
    expect(canSplit({ w: 641, h: 400 }, 'down', min)).toBe(false);
    expect(canSplit({ w: 641, h: 400 }, 'four', min)).toBe(false);
    expect(canSplit({ w: 641, h: 401 }, 'four', min)).toBe(true);
  });

  it('opens beside or below as a tab when the pane has no room', () => {
    const p = only(initialChat());
    expect(withRoom(whereTo(p, p.id, 'side'), () => false)).toEqual({ pane: p.id });
    expect(withRoom(whereTo(p, p.id, 'below'), () => false)).toEqual({ pane: p.id });
    expect(withRoom(whereTo(p, p.id, 'below'), () => true)).toEqual({ pane: p.id, edge: 'down' });
  });

  it('offers no drop zone at an edge without room', () => {
    const r = { left: 0, right: 100, top: 0, bottom: 100, width: 100, height: 100 };
    const el = { getBoundingClientRect: () => r } as HTMLElement;
    const atLeft = { clientX: 5, clientY: 50 };
    expect(zoneAt(atLeft, el)).toBe('left');
    expect(zoneAt(atLeft, el, (side) => side !== 'left')).toBe('center');
    expect(zoneAt({ clientX: 13, clientY: 50 }, el)).toBe('center');
    const wide = { ...r, right: 2000, width: 2000 };
    const big = { getBoundingClientRect: () => wide } as HTMLElement;
    expect([79, 81].map((x) => zoneAt({ clientX: x, clientY: 50 }, big))).toEqual(['left', 'center']);
  });
});

describe('show', () => {
  it('selects an open tab of that kind anywhere, else opens it in the first pane', () => {
    const p = only(initialChat());
    let root = run(p, { type: 'split', pane: p.id, edge: 'right' });
    const right = panes(root)[1];
    root = run(root, open(right.id, 'Tasks'), { type: 'select', pane: right.id, tab: right.tabs[0].id });
    root = run(root, { type: 'show', opens: 'tasks', title: 'Tasks' });
    expect(findPane(root, right.id)!.tabs.find((t) => t.id === findPane(root, right.id)!.active)?.opens).toBe('tasks');
    root = run(root, { type: 'show', opens: 'usage', title: 'Usage' });
    expect(titles(panes(root)[0])).toEqual(['Chat', 'Usage']);
  });
});

describe('activityOf', () => {
  const of = (state: string) => ({ state, has_dialog: false });
  it('sorts the state words, unknown as resting', async () => {
    const { activityOf } = await import('@handline/app-core/shared');
    const words = (l: string[]) => l.map((w) => activityOf(of(w)));
    expect(words(['running', 'starting', 'queued'])).toEqual(['working', 'waking', 'waking']);
    expect(words(['parked', 'no_terminal'])).toEqual(['asleep', 'asleep']);
    expect(words(['stalled', 'waiting'])).toEqual(['error', 'you']);
    expect(words(['idle', 'something-new'])).toEqual(['resting', 'resting']);
  });

  it('reads AgentView.status: idle state with background work running is working', async () => {
    const { activityOf } = await import('@handline/app-core/shared');
    const status = { state: 'running', reason: 'background', text: '', until: null, since: null, tasks: [] };
    expect(activityOf({ ...of('idle'), status })).toBe('working');
  });

  it('restOf: the prompt cache, not the session, says whether an agent at rest is idle or asleep', async () => {
    const { restOf } = await import('@handline/app-core/shared');
    const acts = ['asleep', 'resting', 'you', 'working', 'held'] as const;
    expect(acts.map((a) => restOf(a, { warm: true }))).toEqual(['resting', 'resting', 'you', 'working', 'held']);
    expect(acts.map((a) => restOf(a, { warm: false }))).toEqual(['asleep', 'asleep', 'you', 'working', 'held']);
  });

  it('waitsOf: a resting or asleep agent with waits_on waits; a working one or one without it does not', async () => {
    const { waitsOf } = await import('#src/layout/agentList.ts');
    const tasks = [{ task: 7, state: 'doing' as const, acting: 'a2', for: 6 }];
    const waits_on = { tasks };
    expect(waitsOf({ ...of('idle'), waits_on })).toEqual(tasks);
    expect(waitsOf({ ...of('parked'), waits_on })).toEqual(tasks);
    expect(waitsOf({ ...of('running'), waits_on })).toBeNull();
    expect(waitsOf({ ...of('waiting'), waits_on })).toBeNull();
    expect(waitsOf({ ...of('idle'), waits_on: null })).toBeNull();
  });
});

describe('restarting', () => {
  it('is a settings change or an asked restart under way, not a move or a full context', async () => {
    const { restarting } = await import('#src/layout/agentList.ts');
    const h = (cause: string) => ({ handoff: { cause, phase: 'waiting' as const, since: '' } });
    expect([
      restarting(h('settings_applied')),
      restarting(h('restart')),
      restarting(h('chat_continued')),
      restarting(h('move')),
      restarting({}),
    ]).toEqual([true, true, true, false, false]);
  });
});

describe('holdLine', () => {
  const status = ({ state, reason, text, tasks = [] }: { state: string; reason: string; text: string; tasks?: number[] }) => ({
    state,
    reason,
    text,
    until: null,
    since: null,
    tasks,
  });
  it('an agent waiting on tasks rests with them as its waits, not held', async () => {
    const { activityOf } = await import('@handline/app-core/shared');
    const { holdLine, waitsOf } = await import('#src/layout/agentList.ts');
    const a = {
      state: 'idle',
      has_dialog: false,
      status: status({ state: 'waiting', reason: 'task', text: 'blocked by T8771 (human)', tasks: [8771, 8772] }),
    };
    expect(activityOf(a)).toBe('resting');
    expect(holdLine(a)).toBeNull();
    expect(waitsOf({ ...a, task: { id: 9 } })?.map((w) => [w.task, w.for, w.fromStatus])).toEqual([
      [8771, 9, true],
      [8772, 9, true],
    ]);
  });
  it('a stop is a fault and says its own line; a working agent has none', async () => {
    const { activityOf } = await import('@handline/app-core/shared');
    const { holdLine } = await import('#src/layout/agentList.ts');
    const a = {
      state: 'stalled',
      has_dialog: false,
      status: status({ state: 'stopped', reason: 'stalled', text: 'stalled until someone unstalls it' }),
    };
    expect(activityOf(a)).toBe('error');
    expect(holdLine(a)).toBe('Stalled until someone unstalls it');
    expect(holdLine({ state: 'running', has_dialog: false })).toBeNull();
  });
  it('a restart for a changed model says so while the agent still works, then while it starts', async () => {
    const { activityOf } = await import('@handline/app-core/shared');
    const { holdLine } = await import('#src/layout/agentList.ts');
    const h = { cause: 'settings_applied', settings: ['model'], since: '2026-11-08T12:00:00Z' };
    const waiting = { state: 'running', has_dialog: false, handoff: { ...h, phase: 'waiting' as const } };
    expect(activityOf(waiting)).toBe('working');
    expect(holdLine(waiting)).toBe('Waiting for its turn to end, then restarts: model changed');
    const starting = { state: 'idle', has_dialog: false, handoff: { ...h, phase: 'starting' as const } };
    expect(holdLine(starting)).toBe('Starting a new session to restart: model changed');
    expect(holdLine({ ...starting, handoff: { ...starting.handoff, cause: 'context_full' } })).toBe(
      'Context full · starting again from the summary…',
    );
    expect(holdLine({ ...starting, handoff: { ...starting.handoff, cause: 'move' } })).toBeNull();
  });
  it("a starting agent shows the daemon's own words with the waking mark", async () => {
    const { activityOf } = await import('@handline/app-core/shared');
    const { holdLine } = await import('#src/layout/agentList.ts');
    const a = { state: 'idle', has_dialog: false, status: status({ state: 'preparing', reason: 'work', text: 'Starting in a moment' }) };
    expect(activityOf(a)).toBe('waking');
    expect(holdLine(a)).toBe('Starting in a moment');
  });
});

describe('close pane', () => {
  it('closes any pane of a split, never the last one', () => {
    const start = only(initialChat());
    const split = reduce(start, { type: 'split', pane: start.id, edge: 'right' });
    expect(panes(reduce(split, { type: 'closePane', pane: start.id })).length).toBe(1);
    expect(reduce(start, { type: 'closePane', pane: start.id })).toBe(start);
  });
});

describe('reopen closed', () => {
  const opened = () => {
    let r = initialChat();
    const p = panes(r)[0].id;
    r = reduce(r, { type: 'open', opens: 'task:1', title: 'T1', to: { pane: p } });
    r = reduce(r, { type: 'open', opens: 'task:2', title: 'T2', to: { pane: p } });
    return r;
  };
  const opens = (r: Node) => panes(r).map((p) => p.tabs.map((t) => t.opens));

  it('a closed tab comes back where it stood', () => {
    const r = opened();
    const p = panes(r)[0];
    const close: Action = { type: 'closeTab', pane: p.id, tab: p.tabs[1].id };
    const c = closedBy(r, reduce(r, close), close)!;
    const reopened = reopen(reduce(r, close), c, p.id);
    expect(opens(reopened)).toEqual([['chat', 'task:1', 'task:2']]);
  });

  it('a terminal or a refused close is not kept', () => {
    let r = opened();
    const p = panes(r)[0];
    r = reduce(r, { type: 'open', opens: 'shell:abc', title: 'Terminal', to: { pane: p.id } });
    expect(
      closedBy(r, reduce(r, { type: 'closeTab', pane: p.id, tab: panes(r)[0].tabs[3].id }), {
        type: 'closeTab',
        pane: p.id,
        tab: panes(r)[0].tabs[3].id,
      }),
    ).toBeNull();
    expect(closedBy(r, reduce(r, { type: 'closePane', pane: p.id }), { type: 'closePane', pane: p.id })).toBeNull();
  });

  it('a closed pane brings all its tabs back into the fallback pane; one already open is only shown', () => {
    let r = initialChat();
    const first = panes(r)[0].id;
    r = reduce(r, { type: 'open', opens: 'task:1', title: 'T1', to: { pane: first, edge: 'right' } });
    const side = panes(r)[1];
    r = reduce(r, { type: 'open', opens: 'task:2', title: 'T2', to: { pane: side.id } });
    const close: Action = { type: 'closePane', pane: side.id };
    const c = closedBy(r, reduce(r, close), close)!;
    expect(c.tabs.map((t) => t.tab.opens)).toEqual(['task:1', 'task:2']);
    let after = reduce(r, close);
    after = reduce(after, { type: 'open', opens: 'task:2', title: 'T2', to: { pane: first } });
    const back = reopen(after, c, first);
    expect(opens(back)).toEqual([['chat', 'task:2', 'task:1']]);
  });
});

describe("an agent's own tab", () => {
  it('carries the agent', async () => {
    const { carry, ownedBy, labelOf } = await import('#src/layout/kinds.tsx');
    expect(carry('shell', 'a5')).toBe('shell|a5');
    expect(carry('tasks', 'a5')).toBe('tasks');
    expect(ownedBy('shell:t3|a5')).toEqual({ kind: 'shell:t3', agent: 'a5' });
    expect(ownedBy('web:https://x@y.z')).toBeNull();
    expect(ownedBy('file:node_modules/@types/x.md')).toBeNull();
    expect(carry('file:node_modules/@types/x.md', 'a5')).toBe('file:node_modules/@types/x.md|a5');
    expect(labelOf('shell|a5', () => 'town')).toBe('Agent terminal · town');
    // Tasks never carries one, but a desk's papers in the town open one agent's.
    expect(ownedBy('tasks|a5')).toEqual({ kind: 'tasks', agent: 'a5' });
    expect(labelOf('tasks|a5', () => 'town')).toBe('Tasks · town');
    // A joined cluster's tab reads as the tab it opens, never as its raw key.
    expect(labelOf('@b8e953a2/chat:a14', () => 'town')).toBe('town chat');
  });

  it('opens a task from a joined chat in that cluster, whichever workspace is on screen', async () => {
    const { opensIn } = await import('#src/connection/clusters.tsx');
    expect(opensIn('b8e953a2', 'task:9720')).toBe('@b8e953a2/task:9720');
    expect(opensIn('b8e953a2', '@b8e953a2/task:9720')).toBe('@b8e953a2/task:9720');
    expect(opensIn('', 'task:9720')).toBe('task:9720');
  });

  it('is opened naming the agent it was asked from, so focusing it never leaves it with no agent to draw', async () => {
    const { openFrom } = await import('#src/layout/openFrom.ts');
    const root = initialChat();
    const pane = only(root).id;
    const sent: Action[] = [];
    const ctx = { root, agent: 'a5', dispatch: (a: Action) => void sent.push(a), nameOf: (k: string) => k, focus: () => {} };
    openFrom(ctx, { from: pane, bare: 'shell', how: 'side' });
    openFrom(ctx, { from: pane, bare: 'tasks', how: 'side' });
    openFrom({ ...ctx, agent: null }, { from: pane, bare: 'shell', how: 'side' });
    // A joined cluster's agent keeps its cluster, so a focus there never turns the tab to this Mac's agent of that name.
    openFrom({ ...ctx, agent: '@c1/bob' }, { from: pane, bare: 'shell', how: 'side' });
    openFrom({ ...ctx, agent: '@c1/bob' }, { from: pane, bare: '@c1/diff', how: 'side' });
    openFrom({ ...ctx, agent: '@c1/bob' }, { from: pane, bare: '@c2/shell', how: 'side' });
    expect(sent.map((a) => (a.type === 'open' ? a.opens : a.type))).toEqual([
      'shell|a5',
      'tasks',
      'shell',
      '@c1/shell|bob',
      '@c1/diff|bob',
      '@c2/shell',
    ]);
    // Asked again from the same agent, the tab already open comes up instead of a second one.
    const opened = run(root, sent[0]);
    sent.length = 0;
    openFrom({ ...ctx, root: opened }, { from: pane, bare: 'shell' });
    expect(sent.map((a) => a.type)).toEqual(['show']);
  });
});

describe('the agent a tab shows', () => {
  it('reads it from a chat or an agent kind, with its cluster', async () => {
    const { agentOf } = await import('#src/layout/screenLayout.ts');
    expect(agentOf('chat:a5')).toBe('a5');
    expect(agentOf('shell|a5')).toBe('a5');
    expect(agentOf('@c1/chat:a5')).toBe('@c1/a5');
    expect(agentOf('tasks')).toBeNull();
    expect(agentOf(undefined)).toBeNull();
  });
  it('the office of a tab is that of its workspace page or its agent, with its cluster; a page of no workspace has none', async () => {
    const { officeOf } = await import('#src/layout/screenLayout.ts');
    expect(officeOf('ws:w2/settings')).toEqual({ workspace: 'w2' });
    expect(officeOf('@c1/ws:w2')).toEqual({ workspace: '@c1/w2' });
    expect(officeOf('@c1/chat:a5')).toEqual({ agent: '@c1/a5' });
    expect(officeOf('@c1/agent:a5')).toEqual({ agent: '@c1/a5' });
    expect([officeOf('tasks'), officeOf(undefined)]).toEqual([null, null]);
  });
});

it('dropTabs leaves out closed tabs, so Back does not bring them back; a pane left empty goes', async () => {
  const { dropTabs, pane, panes } = await import('#src/layout/tree.ts');
  const a = { id: 'a', title: 'A', opens: 'chat:x' };
  const b = { id: 'b', title: 'B', opens: 'shell:1|x' };
  const c = { id: 'c', title: 'C', opens: 'tasks' };
  const root = { kind: 'split' as const, id: 's', axis: 'x' as const, ratio: 0.5, a: pane([a, b]), b: pane([c]) };
  const after = dropTabs(root, new Set(['b', 'c']));
  expect(panes(after).flatMap((p) => p.tabs.map((t) => t.id))).toEqual(['a']);
});

describe('a sidebar pick', () => {
  const kind = (o?: string) => (o?.startsWith('web') ? 'kept' : o?.startsWith('chat:') ? 'chat' : 'other');
  const tab = (opens: string) => ({ id: opens, title: opens, opens });
  const two = (a: string, b: string) => ({
    kind: 'split' as const,
    id: 's',
    axis: 'x' as const,
    ratio: 0.5,
    a: pane([tab(a)]),
    b: pane([tab(b)]),
  });
  const pick = (root: Node, from: string) => pickInto({ root, from, opens: 'chat:b', title: 'Chat', kind });

  it('from a focused chat pane, replaces its shown tab', () => {
    const root = two('chat:a', 'web:x');
    const p = panes(root)[0];
    expect(pick(root, p.id)).toEqual({ pane: p.id, action: { type: 'navigate', pane: p.id, opens: 'chat:b', title: 'Chat' } });
  });

  it('from a focused Web tab, goes to the chat pane beside and leaves the Web tab', () => {
    const root = two('chat:a', 'web:x');
    const [chat, web] = panes(root);
    const r = pick(root, web.id);
    expect(r.pane).toBe(chat.id);
    const after = reduce(root, r.action);
    expect(panes(after)[1].tabs.map((t) => t.opens)).toEqual(['web:x']);
    expect(panes(after)[0].tabs.map((t) => t.opens)).toEqual(['chat:b']);
  });

  it('from a focused Web tab with no chat pane, opens a new tab beside it in its pane', () => {
    const root = two('tasks', 'web:x');
    const web = panes(root)[1];
    const after = reduce(root, pick(root, web.id).action);
    expect(panes(after)[1].tabs.map((t) => t.opens)).toEqual(['web:x', 'chat:b']);
    expect(panes(after)[0].tabs.map((t) => t.opens)).toEqual(['tasks']);
  });
});
