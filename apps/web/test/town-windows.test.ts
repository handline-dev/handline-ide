import { describe, expect, it } from 'vitest';
import { panes, stepRatio, type Node } from '#src/layout/tree.ts';
import {
  GAP,
  NONE,
  WIN_MOST,
  WIN_W,
  chatsShown,
  closedIn,
  focusIn,
  holdsOpen,
  kept,
  nearOpens,
  paneShowing,
  reduceWindows,
  sheetOf,
  widthsIn,
  withNear,
  type WindowAction,
  type Windows,
} from '#src/town/windows.ts';

const run = (w: Windows, ...actions: WindowAction[]) => actions.reduce(reduceWindows, w);
const show = (opens: string, side?: 'left' | 'right'): WindowAction => ({ type: 'show', opens, title: opens, side });
const put = (opens: string, side: 'left' | 'right'): WindowAction => ({ type: 'place', what: { opens, title: opens }, side });
const opens = (n: Node | null | undefined) => (n ? panes(n).map((p) => p.tabs.map((t) => t.opens)) : null);
const first = (n: Node) => panes(n)[0];
const all = (n: Node) => ({ from: first(n).id, tabs: first(n).tabs.map((t) => t.id), shown: first(n).active });

describe('divider keys', () => {
  it('step a twentieth of the whole, within the bounds', () => {
    expect(stepRatio(0.5, 1)).toBeCloseTo(0.55);
    expect(stepRatio(0.42, -1)).toBeCloseTo(0.37);
    expect(stepRatio(0.98, 1)).toBe(1);
    expect(stepRatio(0.02, -1)).toBe(0);
  });
});

describe('town windows', () => {
  it('opens a click in the place asked, then the free one, brings up what is open already, and drops a window whose last tab closes', () => {
    const w = run(NONE, show('chat:api', 'left'), show('chat:web', 'left'), show('chat:api', 'right'));
    expect(opens(w.left?.root)).toEqual([['chat:api']]);
    expect(opens(w.right?.root)).toEqual([['chat:web']]);
    expect(w.left?.w).toBe(WIN_W);
    const full = run(w, show('task:7', 'right'));
    expect(opens(full.right?.root)).toEqual([['chat:web', 'task:7']]);
    const p = first(w.left!.root);
    expect(run(w, { type: 'tree', action: { type: 'closeTab', pane: p.id, tab: p.tabs[0].id } }).left).toBeNull();
  });

  it('opens a click in the tab bar it is given while that is there', () => {
    const w = run(NONE, show('chat:api'));
    const p = first(w.right!.root);
    expect(opens(run(w, { type: 'show', opens: 'task:7', title: 'T7', pane: p.id }).right?.root)).toEqual([['chat:api', 'task:7']]);
    expect(opens(run(w, { type: 'show', opens: 'task:7', title: 'T7', pane: 'gone', side: 'right' }).left?.root)).toEqual([['task:7']]);
  });

  it('moves a whole window to the free place keeping its pane and width, and tabs into a taken place join its window', () => {
    const w = run(NONE, show('chat:api', 'right'), { type: 'width', side: 'right', w: 520 });
    const moved = run(w, { type: 'place', what: all(w.right!.root), side: 'left' });
    expect(moved.right).toBeNull();
    expect(moved.left).toMatchObject({ w: 520 });
    expect(first(moved.left!.root).id).toBe(first(w.right!.root).id);
    const two = run(moved, put('task:7', 'right'), put('chat:web', 'right'));
    expect(opens(two.right?.root)).toEqual([['task:7', 'chat:web']]);
    // What is open already moves rather than opening twice.
    const again = run(two, put('chat:api', 'right'));
    expect(again.left).toBeNull();
    expect(opens(again.right?.root)).toEqual([['task:7', 'chat:web', 'chat:api']]);
  });

  it('moves a tab across windows, and a move onto a tab bar that is gone keeps the tabs where they were', () => {
    const w = run(NONE, show('chat:api', 'right'), show('task:7', 'left'));
    const l = first(w.left!.root);
    const moved = run(w, { type: 'tree', action: { type: 'move', from: l.id, tab: l.tabs[0].id, to: { pane: first(w.right!.root).id } } });
    expect(opens(moved.right?.root)).toEqual([['chat:api', 'task:7']]);
    expect(moved.left).toBeNull();
    expect(run(w, { type: 'tree', action: { type: 'move', from: l.id, tab: l.tabs[0].id, to: { pane: 'gone' } } })).toBe(w);
  });

  it('a tab bar asking to show or open what another one holds brings that one up, never a second copy', () => {
    const w = run(NONE, show('chat:api', 'right'), put('task:7', 'right'), put('chat:web', 'left'));
    const l = first(w.left!.root);
    const opened = run(w, { type: 'tree', action: { type: 'open', opens: 'chat:api', title: 'api', to: { pane: l.id } } });
    expect(opens(opened.left?.root)).toEqual([['chat:web']]);
    expect(chatsShown(opened)).toEqual(new Set(['api', 'web']));
  });

  it('makes one window big and small again, and forgets it when that window goes', () => {
    const w = run(NONE, show('chat:api', 'right'), { type: 'max', side: 'right' });
    expect(w.max).toBe('right');
    expect(run(w, { type: 'max', side: null }).max).toBeNull();
    expect(run(w, { type: 'max', side: 'left' }).max).toBeNull();
    const p = first(w.right!.root);
    expect(run(w, { type: 'tree', action: { type: 'closeTab', pane: p.id, tab: p.tabs[0].id } }).max).toBeNull();
  });

  it('gives the keys to a pane that is there, else the big window, else the first', () => {
    const w = run(NONE, show('chat:api', 'right'), show('task:7', 'left'));
    const [l, r] = [first(w.left!.root).id, first(w.right!.root).id];
    expect(focusIn(w, r)).toBe(r);
    expect(focusIn(w, 'gone')).toBe(l);
    expect(focusIn(run(w, { type: 'max', side: 'right' }), 'gone')).toBe(r);
    expect(focusIn(NONE, 'gone')).toBe('');
  });
});

describe('window widths', () => {
  it('draws each no wider than its share of the town, and two that would meet narrower together', () => {
    const one = run(NONE, show('a', 'left'), { type: 'width', side: 'left', w: 5000 });
    expect(widthsIn(1200, one)).toEqual({ left: 1200 * WIN_MOST, right: 0 });
    const two = run(one, { type: 'width', side: 'left', w: 700 }, show('b', 'right'), { type: 'width', side: 'right', w: 700 });
    const d = widthsIn(1200, two);
    expect(d.left + d.right).toBeCloseTo(1200 - 3 * GAP);
    expect(d.left).toBeCloseTo(d.right);
    const lone = run(NONE, show('a'));
    expect(widthsIn(1200, lone)).toEqual({ left: 0, right: WIN_W });
  });
});

describe('on a phone width', () => {
  it('puts the left window into the sheet, keeping what the right one showed first, and makes nothing big', () => {
    const w = run(NONE, show('requests', 'right'), show('chat:web', 'left'), { type: 'max', side: 'left' });
    const sheet = sheetOf(w);
    expect([sheet.left, sheet.max]).toEqual([null, null]);
    expect(opens(sheet.right?.root)).toEqual([['requests', 'chat:web']]);
    const left = run(NONE, show('chat:web', 'left'));
    expect(opens(sheetOf(left).right?.root)).toEqual([['chat:web']]);
  });
  it('leaves windows with nothing on the left as they are', () => {
    const w = run(NONE, show('chat:api'));
    expect(sheetOf(w)).toBe(w);
  });
});

describe('a tab bar holding something', () => {
  it('holds it behind another tab too, where it no longer shows', () => {
    const one = run(NONE, put('chat:a', 'left'));
    const two = run(one, { type: 'show', opens: 'chat:b', title: 'b', pane: first(one.left!.root).id });
    expect([holdsOpen(two, 'chat:a'), !!paneShowing(two, 'chat:a'), holdsOpen(two, 'chat:c')]).toEqual([true, false, false]);
  });
});

describe('the nearby tab', () => {
  const near = (o: string | null): WindowAction => ({ type: 'near', opens: o, title: o ?? '' });

  it('opens in a free place, the right first, follows to the next thing and goes as the founder walks off', () => {
    const one = run(NONE, near('chat:ui'));
    expect(opens(one.right?.root)).toEqual([['chat:ui']]);
    expect(nearOpens(one)).toBe('chat:ui');
    const two = run(one, near('chat:lead'));
    expect(opens(two.right?.root)).toEqual([['chat:lead']]);
    expect(run(two, near(null))).toEqual(NONE);
    expect(opens(run(NONE, show('tasks', 'right'), near('chat:ui')).left?.root)).toEqual([['chat:ui']]);
  });

  it('with both places taken, is a tab in the right window that goes again and leaves that window as it was', () => {
    const w = run(NONE, show('tasks', 'left'), show('chat:api', 'right'));
    const with_ = run(w, near('chat:ui'));
    expect(opens(with_.right?.root)).toEqual([['chat:api', 'chat:ui']]);
    // Something opened in that window beside it does not keep it.
    const more = run(with_, { type: 'show', opens: 'task:7', title: 'T7', pane: first(with_.right!.root).id });
    expect(nearOpens(more)).toBe('chat:ui');
    expect(opens(run(more, near(null)).right?.root)).toEqual([['chat:api', 'task:7']]);
    // Going, it leaves up the tab that was up before it.
    const r = first(w.right!.root);
    const three = run(w, { type: 'show', opens: 'b', title: 'b', pane: r.id }, { type: 'show', opens: 'c', title: 'c', pane: r.id });
    const backUp = run(three, { type: 'tree', action: { type: 'select', pane: r.id, tab: first(three.right!.root).tabs[1].id } });
    const after = run(backUp, near('chat:ui'), near(null));
    expect(paneShowing(after, 'b')).toBeTruthy();
  });

  it('opens in the big window while there is one, and a big window moved whole stays big', () => {
    const w = run(NONE, show('tasks', 'left'), { type: 'max', side: 'left' }, near('chat:ui'));
    expect([opens(w.left?.root), w.right, w.max]).toEqual([[['tasks', 'chat:ui']], null, 'left']);
    const big = run(NONE, show('tasks', 'left'), { type: 'max', side: 'left' });
    expect(run(big, { type: 'place', what: all(big.left!.root), side: 'right' }).max).toBe('right');
  });

  it('stays as a tab of its own once moved, given a tab beside it, resized or made big, and picking it changes nothing', () => {
    const w = run(NONE, near('chat:ui'));
    const p = first(w.right!.root);
    expect(run(w, { type: 'tree', action: { type: 'select', pane: p.id, tab: p.active } }).near).toBe(w.near);
    expect(run(w, { type: 'place', what: all(w.right!.root), side: 'left' }).near).toBeNull();
    expect(run(w, { type: 'width', side: 'right', w: 500 }).near).toBeNull();
    expect(run(w, { type: 'max', side: 'right' }).near).toBeNull();
    const opened = run(w, { type: 'tree', action: { type: 'open', opens: 'tasks', title: 'Tasks', to: { pane: p.id } } });
    expect(opened.near).toBeNull();
    expect(run(opened, near('chat:lead')).left).not.toBeNull();
  });

  it('keeps nothing: it is left out of what is saved, does not take the keys by itself, and comes back with a step back', () => {
    const w = run(NONE, near('chat:ui'));
    expect(kept(w)).toEqual(NONE);
    expect(focusIn(w, '')).toBe('');
    expect(sheetOf(w).right).toBeNull();
    const saved = run(NONE, show('tasks', 'left'));
    const back = withNear(saved, w);
    expect([opens(back.left?.root), nearOpens(back)]).toEqual([[['tasks']], 'chat:ui']);
  });
});

describe('reopening a close', () => {
  const close = (w: Windows, side: 'left' | 'right'): WindowAction => {
    const p = first(w[side]!.root);
    return { type: 'tree', action: { type: 'closeTab', pane: p.id, tab: p.active } };
  };
  const closeAndKeep = (w: Windows, side: 'left' | 'right') => {
    const a = close(w, side);
    return { gone: closedIn(w, a)!, after: reduceWindows(w, a) };
  };

  it('puts a tab back in its window, and a window whose last tab closed back in its place at its width', () => {
    const one = run(NONE, show('chat:api', 'left'));
    const two = run(one, { type: 'show', opens: 'tasks', title: 'tasks', pane: first(one.left!.root).id });
    const tab = closeAndKeep(two, 'left');
    expect(opens(tab.after.left?.root)).toEqual([['chat:api']]);
    expect(opens(run(tab.after, { type: 'reopen', closed: tab.gone }).left?.root)).toEqual([['chat:api', 'tasks']]);

    const pair = run(NONE, show('chat:api', 'left'), show('chat:web', 'right'), { type: 'width', side: 'left', w: 520 });
    const win = closeAndKeep(pair, 'left');
    expect(win.after.left).toBeNull();
    const back = run(win.after, { type: 'reopen', closed: win.gone });
    expect([opens(back.left?.root), back.left?.w, opens(back.right?.root)]).toEqual([[['chat:api']], 520, [['chat:web']]]);
  });

  it('brings up a closed tab opened again since, and opens a closed nearby tab as a tab of its own', () => {
    const w = run(NONE, show('chat:api', 'left'));
    const { gone, after } = closeAndKeep(w, 'left');
    const again = run(after, show('chat:api', 'right'));
    expect(opens(run(again, { type: 'reopen', closed: gone }).right?.root)).toEqual([['chat:api']]);

    const near = closeAndKeep(run(NONE, { type: 'near', opens: 'tasks', title: 'Tasks' }), 'right');
    const back = run(near.after, { type: 'reopen', closed: near.gone });
    expect([opens(back.right?.root), back.near]).toEqual([[['tasks']], null]);
    // Asked back while the nearby tab shows it, it is kept when the founder walks on.
    const shownNear = run(near.after, { type: 'near', opens: 'tasks', title: 'Tasks' }, { type: 'reopen', closed: near.gone });
    expect(opens(run(shownNear, { type: 'near', opens: null, title: '' }).right?.root)).toEqual([['tasks']]);
  });

  it('opens a window closed whole again in one go, its tabs in their order', () => {
    const one = run(NONE, show('chat:a', 'left'));
    const pane = first(one.left!.root).id;
    const three = run(one, ...['chat:b', 'chat:c'].map((o): WindowAction => ({ type: 'show', opens: o, title: o, pane })));
    const shut: WindowAction = { type: 'closeTabs', pane, tabs: first(three.left!.root).tabs.map((t) => t.id) };
    const gone = closedIn(three, shut)!;
    expect(run(three, shut).left).toBeNull();
    const back = run(three, shut, { type: 'reopen', closed: gone });
    expect(opens(back.left?.root)).toEqual([['chat:a', 'chat:b', 'chat:c']]);
  });
});
