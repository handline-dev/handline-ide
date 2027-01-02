import { describe, expect, it } from 'vitest';
import { panes, stepRatio, type Node } from '#src/layout/tree.ts';
import { columnsOf } from '#src/town/columns.ts';
import { nearIn } from '#src/town/nearPlace.ts';
import {
  EDGE,
  GAP,
  NONE,
  STRIP,
  WIN_MOST,
  WIN_W,
  chatsShown,
  clearAt,
  closedIn,
  columnIn,
  focusIn,
  grownAs,
  holdsOpen,
  mostIn,
  placedWidth,
  paneShowing,
  pushedIn,
  reduceWindows,
  sheetOf,
  shutBy,
  widthsIn,
  type WindowAction,
  type Windows,
} from '#src/town/windows.ts';

const run = (w: Windows, ...actions: WindowAction[]) => actions.reduce(reduceWindows, w);
const show = (opens: string, side?: 'left' | 'right'): WindowAction => ({ type: 'show', opens, title: opens, side });
const put = (opens: string, side: 'left' | 'right'): WindowAction => ({ type: 'place', what: { opens, title: opens }, side });
const opens = (n: Node | null | undefined) => (n ? panes(n).map((p) => p.tabs.map((t) => t.opens)) : null);
const min = { w: 320, h: 200 };
const wide = (width: number, w: Windows) => widthsIn(width, w, min);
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

  it("opens a localhost page once for each agent it is opened from, and brings up that agent's", () => {
    const page = (from: string | null): WindowAction => ({ type: 'show', opens: 'web:http://localhost:8731/', title: 'Web', from });
    const w = run(NONE, page('bob'), page(null), page('bob'));
    expect([w.right, w.left].map((x) => first(x!.root).tabs.map((t) => t.from))).toEqual([['bob'], [null]]);
  });

  it('keeps the recorded server of a page it opens, brings up, closes and opens again, and carries to the other window', () => {
    const opens = 'web:http://localhost:8731/';
    const running = { node: 'mini', id: 'row', address: '127.0.0.1', port: 8731 };
    const at = (w: Windows) => first(w.right!.root);
    const w = run(NONE, { type: 'show', opens, title: 'Web', running }, { type: 'show', opens, title: 'Web', from: null });
    // The recorded server's page and this Mac's page on the same address are two tabs.
    expect([at(w), first(w.left!.root)].map((p) => p.tabs[0].running)).toEqual([running, undefined]);
    expect([holdsOpen(w, { opens, running }), holdsOpen(w, { opens, running: { ...running, node: 'other' } })]).toEqual([true, false]);
    const close: WindowAction = { type: 'closeTabs', pane: at(w).id, tabs: [at(w).tabs[0].id] };
    const again = run(w, close, { type: 'reopen', closed: closedIn(w, close)! });
    expect(at(again).tabs[0].running).toEqual(running);
    // A tab bar's own show of it, as a link pressed in the page asks.
    const shown = run(NONE, { type: 'show', opens: 'chat:api', title: 'api' });
    const asked: WindowAction = { type: 'tree', action: { type: 'open', opens, title: 'Web', running, to: { pane: at(shown).id } } };
    const moved = run(run(shown, asked), { type: 'place', what: { opens, title: 'Web', running }, side: 'left' });
    expect(first(moved.left!.root).tabs[0].running).toEqual(running);
  });

  it('a tab the IDE carries over is the same tab here, by its id, on what the IDE has it on now', () => {
    const page = (opens: string): WindowAction => ({ type: 'show', opens, title: 'Web', id: 'ide-tab' });
    const w = run(NONE, page('web:https://a.dev/'));
    expect(first(w.right!.root).tabs.map((t) => t.id)).toEqual(['ide-tab']);
    const moved = run(w, show('chat:api', 'right'), page('web:https://a.dev/next'));
    expect(opens(moved.right?.root)).toEqual([['web:https://a.dev/next']]);
    expect(first(moved.right!.root).active).toBe('ide-tab');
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

  it('an open of a tab held already, by its id, brings that tab up, never a second tab with its id', () => {
    const w = run(
      NONE,
      { type: 'show', opens: 'web:https://a.test/start', title: 'Web', side: 'right', id: 'page' },
      put('chat:web', 'left'),
    );
    const l = first(w.left!.root);
    const action = { type: 'open', opens: 'web:https://a.test/now', title: 'Web', to: { pane: l.id }, id: 'page' } as const;
    const opened = run(w, { type: 'tree', action });
    expect(opens(opened.left?.root)).toEqual([['chat:web']]);
    expect(panes(opened.right!.root).flatMap((p) => p.tabs.map((t) => t.id))).toEqual(['page']);
  });

  it('gives the keys to a pane that is there, else the first on screen', () => {
    const w = run(NONE, show('chat:api', 'right'), show('task:7', 'left'));
    const [l, r] = [first(w.left!.root).id, first(w.right!.root).id];
    expect(focusIn(w, r)).toBe(r);
    expect(focusIn(w, 'gone')).toBe(l);
    expect(focusIn(run(w, { type: 'fill', side: 'right' }), l)).toBe(r);
    expect(focusIn(NONE, 'gone')).toBe('');
  });
});

describe('window widths', () => {
  it('draws each at its width, no wider than the town, and two that would meet narrower together', () => {
    const one = run(NONE, show('a', 'left'), { type: 'width', side: 'left', w: 5000 });
    expect(wide(1200, one)).toEqual({ left: 1200 - 2 * GAP, right: 0 });
    const lone = run(NONE, show('a', 'left'));
    expect(mostIn({ width: 1200, w: lone, side: 'left', min })).toBe(1200 * WIN_MOST);
    const two = run(one, { type: 'width', side: 'left', w: 700 }, show('b', 'right'), { type: 'width', side: 'right', w: 700 });
    const d = wide(1200, two);
    expect(d.left + d.right).toBeCloseTo(1200 - 3 * GAP);
    expect(d.left).toBeCloseTo(d.right);
    const plain = run(NONE, show('a'));
    expect(wide(1200, plain)).toEqual({ left: 0, right: WIN_W });
  });
});

describe('two windows side by side', () => {
  const two = run(NONE, show('a', 'left'), show('b', 'right'), { type: 'width', side: 'left', w: 600 });
  const room = 1200 - 3 * GAP;

  it('one widened over the other narrows it by as much, down to its least, where the edge stops', () => {
    expect(pushedIn({ width: 1200, w: two, side: 'right', min, px: room - 600 })).toBe(600);
    expect(pushedIn({ width: 1200, w: two, side: 'right', min, px: room - 450 })).toBe(450);
    expect(mostIn({ width: 1200, w: two, side: 'right', min })).toBe(room - min.w);
    expect(pushedIn({ width: 1200, w: two, side: 'right', min, px: room - 100 })).toBe(min.w);
    expect(pushedIn({ width: 1200, w: two, side: 'left', min, px: room - 400 })).toBe(400);
    expect(pushedIn({ width: 1200, w: two, side: 'left', min, px: 300 })).toBe(WIN_W);
  });

  it('never stops an edge short of where it is drawn in a town too narrow for both', () => {
    const squeezed = run(two, { type: 'width', side: 'left', w: 900 }, { type: 'width', side: 'right', w: 300 });
    expect(mostIn({ width: 1000, w: squeezed, side: 'left', min })).toBeCloseTo(wide(1000, squeezed).left);
  });

  it('leaves one hidden or folded as it is, and a window alone has nothing to push', () => {
    expect(pushedIn({ width: 1200, w: run(two, { type: 'hide', side: 'left' }), side: 'right', min, px: 900 })).toBeNull();
    expect(pushedIn({ width: 1200, w: run(two, { type: 'fill', side: 'right' }), side: 'right', min, px: 900 })).toBeNull();
    expect(pushedIn({ width: 1200, w: run(NONE, show('a')), side: 'right', min, px: 700 })).toBeNull();
  });
});

describe('on a phone width', () => {
  it('puts the left window into the sheet, keeping what the right one showed first, and fills nothing', () => {
    const w = run(NONE, show('requests', 'right'), show('chat:web', 'left'), { type: 'fill', side: 'left' });
    const sheet = sheetOf(w);
    expect([sheet.left, sheet.fill, sheet.folded]).toEqual([null, null, null]);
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
    expect([holdsOpen(two, { opens: 'chat:a' }), !!paneShowing(two, { opens: 'chat:a' }), holdsOpen(two, { opens: 'chat:c' })]).toEqual([
      true,
      false,
      false,
    ]);
  });
});

describe('a window that fills the room', () => {
  const two = run(NONE, show('chat:api', 'left'), show('task:7', 'right'), { type: 'width', side: 'left', w: 520 });
  const full = run(two, { type: 'fill', side: 'right' });

  it('folds the other to a strip, and both come back at their widths', () => {
    expect(wide(1200, full)).toEqual({ left: STRIP, right: 1200 - 3 * GAP - STRIP });
    expect(wide(1200, run(full, { type: 'fill', side: null }))).toEqual({ left: 520, right: WIN_W });
    const alone = run(NONE, show('a'), { type: 'fill', side: 'right' });
    expect(wide(1200, alone)).toEqual({ left: 0, right: 1200 - 2 * GAP });
  });

  it('dragged by its edge it has that width, the other still folded', () => {
    expect(mostIn({ width: 1200, w: full, side: 'right', min })).toBe(1200 - 3 * GAP - STRIP);
    const dragged = run(full, { type: 'width', side: 'right', w: 900 });
    expect(dragged.fill).toBeNull();
    expect(wide(1200, dragged)).toEqual({ left: STRIP, right: 900 });
    const back = wide(1200, run(dragged, { type: 'fill', side: null }));
    expect(back.left + back.right).toBeLessThanOrEqual(1200 - 3 * GAP + 0.01);
  });

  it('is wide enough for its columns once it is back', () => {
    const p = first(full.right!.root);
    const to = { pane: p.id, edge: 'right' as const };
    const split = run(full, { type: 'tree', action: { type: 'open', opens: 'x', title: 'x', to } });
    const back = run(split, { type: 'fill', side: null });
    expect(wide(1600, back)).toEqual({ left: 520, right: 2 * min.w + 1 });
  });

  it('ends when something comes up in the other place, or when it goes', () => {
    expect(run(full, show('chat:api'))).toMatchObject({ fill: null, folded: null });
    expect(run(full, put('chat:web', 'left'))).toMatchObject({ fill: null, folded: null });
    const alone = run(NONE, show('a', 'left'), { type: 'fill', side: 'left' });
    expect(run(alone, put('b', 'right')).fill).toBeNull();
    const p = first(full.right!.root);
    expect(run(full, { type: 'tree', action: { type: 'closeTab', pane: p.id, tab: p.active } })).toMatchObject({
      fill: null,
      folded: null,
    });
    expect(paneShowing(full, { opens: 'chat:api' })).toBeUndefined();
  });

  it('let go at the top, it fills with the other slid out past its side, showing the tab let go there', () => {
    const more = run(two, show('chat:web', 'right'));
    const p = first(more.right!.root);
    const topped = run(more, { type: 'top', side: 'right', tab: { pane: p.id, tab: p.tabs[0].id } });
    expect(topped).toMatchObject({ fill: 'right', folded: null, left: { hidden: true } });
    expect(first(topped.right!.root).active).toBe(p.tabs[0].id);
    expect(wide(1200, topped)).toEqual({ left: 520, right: 1200 - 2 * GAP - EDGE });
    expect(run(more, { type: 'top', side: 'right', tab: { pane: p.id, tab: 'gone' } })).toBe(more);
    expect(run(NONE, show('a'), { type: 'top', side: 'right' })).toMatchObject({ fill: 'right', left: null });
    expect(run(full, { type: 'top', side: 'left' })).toMatchObject({ fill: 'left', folded: null, right: { hidden: true } });
    const hid = run(two, { type: 'hide', side: 'left' }, { type: 'top', side: 'right' });
    expect(hid).toMatchObject({ fill: 'right', left: { hidden: true } });
    expect(run(NONE, show('a', 'left'), { type: 'top', side: 'right' }).left?.hidden).toBeFalsy();
  });

  it('moved whole to the free place still fills it', () => {
    const big = run(NONE, show('tasks', 'left'), { type: 'fill', side: 'left' });
    expect(run(big, { type: 'place', what: all(big.left!.root), side: 'right' }).fill).toBe('right');
  });
});

describe('a column a window widens for', () => {
  const drop = (
    w: Windows,
    { width, side, edge, opens = 'web:x' }: { width: number; side: 'left' | 'right'; edge: 'left' | 'right'; opens?: string },
  ): WindowAction => ({
    type: 'tree',
    action: { type: 'open', opens, title: opens, to: { pane: first(w[side]!.root).id, edge } },
    grow: columnIn({ width, w, side, min }),
  });

  it('is a new window wide, the column beside it as wide as it was, and gives its width back as it closes', () => {
    const w = run(NONE, show('chat:api', 'right'));
    const wider = run(w, drop(w, { width: 1600, side: 'right', edge: 'right' }));
    expect(opens(wider.right?.root)).toEqual([['chat:api'], ['web:x']]);
    expect(wider.right?.w).toBe(2 * WIN_W + 1);
    expect([...columnsOf(wider.right!.root, wider.right!.w).values()]).toEqual([WIN_W, WIN_W]);
    const p = panes(wider.right!.root)[1];
    const shut = run(wider, { type: 'tree', action: { type: 'closeTab', pane: p.id, tab: p.active } });
    expect(shut.right?.w).toBe(WIN_W);
  });

  it('keeps every other column as it was, in a window of two', () => {
    const one = run(NONE, show('chat:api', 'left'));
    const w = run(one, drop(one, { width: 2400, side: 'left', edge: 'right' }));
    const split = w.left!.root;
    const uneven = run(w, { type: 'tree', action: { type: 'resize', split: split.id, ratio: 0.4 } });
    const three = run(uneven, drop(uneven, { width: 2400, side: 'left', edge: 'left', opens: 'web:y' }));
    const px = [...columnsOf(three.left!.root, three.left!.w).values()];
    [WIN_W, 384, 576].forEach((x, i) => expect(px[i]).toBeCloseTo(x));
    const p = panes(three.left!.root)[0];
    const shut = run(three, { type: 'tree', action: { type: 'closeTab', pane: p.id, tab: p.active } });
    const after = [...columnsOf(shut.left!.root, shut.left!.w).values()];
    [384, 576].forEach((x, i) => expect(after[i]).toBeCloseTo(x));
  });

  it('stops at the gap to the other window, narrower down to the least pane, then none', () => {
    const w = run(NONE, show('a', 'left'), show('b', 'right'));
    const used = 3 * GAP + 2 * WIN_W + 1;
    expect(columnIn({ width: used + 352, w, side: 'right', min })?.add).toBe(352);
    expect(columnIn({ width: used + 319, w, side: 'right', min })).toBeNull();
    const width = used + 352;
    const wider = run(w, drop(w, { width, side: 'right', edge: 'left' }));
    const wides = wide(width, wider);
    expect(wides.left + wides.right).toBeCloseTo(width - 3 * GAP);
    expect(wides.left).toBe(WIN_W);
    const full = run(w, { type: 'fill', side: 'right' });
    expect(columnIn({ width: 1600, w: full, side: 'right', min })).toBeNull();
  });

  it('stays clear of the nearby window too, while that floats in the free place', () => {
    const w = run(NONE, show('a', 'left'));
    const width = 3 * GAP + 2 * WIN_W + 1 + 400;
    expect(columnIn({ width, w, side: 'left', min })?.add).toBe(WIN_W);
    expect(columnIn({ width, w, side: 'left', min, beside: WIN_W })?.add).toBe(400);
  });

  it('keeps the width when the column only moves within the window', () => {
    const w = run(NONE, show('chat:api', 'right'));
    const wider = run(w, drop(w, { width: 1600, side: 'right', edge: 'right' }));
    const [a, b] = panes(wider.right!.root);
    const moved = run(wider, { type: 'tree', action: { type: 'move', from: b.id, tab: b.active, to: { pane: a.id, edge: 'left' } } });
    expect(moved.right?.w).toBe(wider.right?.w);
    const p = panes(moved.right!.root)[0];
    expect(run(moved, { type: 'tree', action: { type: 'closeTab', pane: p.id, tab: p.active } }).right?.w).toBe(WIN_W);
  });
});

describe('a widened window', () => {
  const closeShown = (p: ReturnType<typeof first>): WindowAction => ({
    type: 'tree',
    action: { type: 'closeTab', pane: p.id, tab: p.active },
  });
  const widened = (w: Windows, pane: string): Windows =>
    run(w, {
      type: 'tree',
      action: { type: 'open', opens: 'web:x', title: 'x', to: { pane, edge: 'right' } },
      grow: columnIn({ width: 1600, w, side: 'left', min }),
    });
  const one = run(NONE, show('chat:api', 'left'));
  const top = first(one.left!.root).id;

  it('gives the width back with a row below, and once the last pane of the new column closes', () => {
    const below = (w: Windows, pane: string) =>
      run(w, { type: 'tree', action: { type: 'open', opens: 'task:7', title: '7', to: { pane, edge: 'down' } } });
    const row = widened(below(one, top), top);
    expect(row.left?.w).toBe(2 * WIN_W + 1);
    expect(run(row, closeShown(panes(row.left!.root)[1])).left?.w).toBe(WIN_W);

    const col = widened(one, top);
    const stacked = below(col, panes(col.left!.root)[1].id);
    const [, upper, lower] = panes(stacked.left!.root);
    const half = run(stacked, closeShown(upper));
    expect(half.left?.w).toBe(2 * WIN_W + 1);
    expect(run(half, closeShown(lower)).left?.w).toBe(WIN_W);
  });

  it('is as the preview shows it when a whole column moves beside another, and no narrower', () => {
    const w = widened(one, top);
    const [a, b] = panes(w.left!.root);
    const grow = columnIn({ width: 1400, w, side: 'left', min, leaving: b.id })!;
    const seen = grownAs(w.left!, { pane: a.id, edge: 'left', grow });
    const move = { type: 'move' as const, from: b.id, tab: b.active, to: { pane: a.id, edge: 'left' as const } };
    const moved = run(w, { type: 'tree', action: move, grow });
    expect(seen).toEqual({ w: 2 * WIN_W + 1, left: 0 });
    expect(moved.left?.w).toBe(seen.w);
    expect(run(moved, closeShown(panes(moved.left!.root)[0])).left?.w).toBe(WIN_W);
  });

  it('gives the width back of a stacked column whose other pane moved out of it', () => {
    const col = widened(one, top);
    const b = panes(col.left!.root)[1];
    const to = { pane: b.id, edge: 'down' as const };
    const three = run(col, { type: 'tree', action: { type: 'open', opens: 'task:7', title: '7', to } });
    const grow = columnIn({ width: 1600, w: three, side: 'left', min, leaving: b.id });
    const move = { type: 'move' as const, from: b.id, tab: b.active, to: { pane: top, edge: 'right' as const } };
    const out = run(three, { type: 'tree', action: move, grow });
    const [, moved, below] = panes(out.left!.root);
    expect(out.left?.w).toBe(3 * WIN_W + 2);
    const less = run(out, closeShown(below));
    expect(less.left?.w).toBeCloseTo(2 * WIN_W + 1);
    expect(run(less, closeShown(moved)).left?.w).toBeCloseTo(WIN_W);
  });

  it('keeps its width as a column it did not widen for moves, and as that closes', () => {
    const big = run(one, { type: 'width', side: 'left', w: 701 });
    const to = { pane: top, edge: 'right' as const };
    const split = run(big, { type: 'tree', action: { type: 'open', opens: 'task:7', title: '7', to } });
    const b = panes(split.left!.root)[1];
    const grow = columnIn({ width: 1600, w: split, side: 'left', min, leaving: b.id });
    const move = { type: 'move' as const, from: b.id, tab: b.active, to: { pane: top, edge: 'left' as const } };
    const moved = run(split, { type: 'tree', action: move, grow });
    expect(moved.left?.w).toBe(701);
    expect(run(moved, closeShown(panes(moved.left!.root)[0])).left?.w).toBe(701);
  });

  it('has the room of the other window when that goes with the tab carried', () => {
    const two = run(one, show('task:7', 'right'));
    expect(columnIn({ width: 1100, w: two, side: 'left', min })).toBeNull();
    expect(columnIn({ width: 1100, w: two, side: 'left', min, leaving: two.right!.root.id })?.add).toBe(WIN_W);
  });

  it('has the nearby window as a tab in its last tab bar when the free place has no room, and says how wide a drop there is', () => {
    const w = widened(one, top);
    const last = panes(w.left!.root).at(-1)!.id;
    for (const width of [1000, 1100]) expect(nearIn({ width, w, min })).toMatchObject({ side: 'left', pane: last });
    expect(nearIn({ width: 1600, w, min })).toEqual({ side: 'right', width: WIN_W });
    const what = { opens: 'tasks', title: 'tasks' };
    const dropped = run(w, { type: 'place', what, side: 'right' });
    expect(placedWidth({ width: 1100, w, min, side: 'right', what })).toBe(wide(1100, dropped).right);
    expect(wide(1100, dropped).right).toBeGreaterThan(min.w);
  });
});

describe('a folded window', () => {
  const two = run(NONE, show('chat:api', 'left'), show('web:x', 'right'), { type: 'fill', side: 'left' });

  it('is back when a tab in it is picked', () => {
    const p = first(two.right!.root);
    expect(run(two, { type: 'tree', action: { type: 'select', pane: p.id, tab: p.active } })).toMatchObject({ fill: null, folded: null });
  });

  it('has the nearby window as a tab in the one that fills, never in the strip', () => {
    expect(nearIn({ width: 1600, w: two, min, keyed: 'left' })).toEqual({ side: 'left', width: 0, pane: first(two.left!.root).id });
  });
});

describe('the nearby window with both places taken', () => {
  const two = run(NONE, show('chat:api', 'left'), show('web:x', 'right'));
  const at = (side: 'left' | 'right') => ({ side, width: 0, pane: first(two[side]!.root).id });

  it('is a tab in the window without the keys, the right one when neither has them', () => {
    expect(nearIn({ width: 1600, w: two, min })).toEqual(at('right'));
    expect(nearIn({ width: 1600, w: two, min, keyed: 'right' })).toEqual(at('left'));
    expect(nearIn({ width: 1600, w: two, min, keyed: 'left' })).toEqual(at('right'));
  });

  it('stays in the tab bar it is in as the keys move, the windows swap or a tab bar opens beside it', () => {
    const left = first(two.left!.root).id;
    expect(nearIn({ width: 1600, w: two, min, keyed: 'left', kept: left })).toEqual(at('left'));
    expect(nearIn({ width: 1600, w: run(two, { type: 'swap' }), min, keyed: 'left', kept: left })).toMatchObject({
      side: 'right',
      pane: left,
    });
    const beside = run(two, { type: 'tree', action: { type: 'open', opens: 'task:7', title: '7', to: { pane: left, edge: 'right' } } });
    expect(nearIn({ width: 1600, w: beside, min, kept: left })).toMatchObject({ side: 'left', pane: left });
  });

  it('is never in a window slid out, and floats with every window out', () => {
    const hid = run(two, { type: 'hide', side: 'right' });
    expect(nearIn({ width: 1600, w: hid, min, keyed: 'left', kept: first(two.right!.root).id })).toEqual(at('left'));
    expect(nearIn({ width: 1600, w: run(hid, { type: 'hide', side: 'left' }), min })).toEqual({ side: 'right', width: WIN_W });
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

  it('brings up a closed tab opened again since', () => {
    const w = run(NONE, show('chat:api', 'left'));
    const { gone, after } = closeAndKeep(w, 'left');
    const again = run(after, show('chat:api', 'right'));
    expect(opens(run(again, { type: 'reopen', closed: gone }).right?.root)).toEqual([['chat:api']]);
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

describe('where a window was closed', () => {
  it('names the place only when its window goes', () => {
    const one = run(NONE, show('chat:api', 'left'));
    const pane = first(one.left!.root).id;
    const two = run(one, { type: 'show', opens: 'tasks', title: 'tasks', pane });
    const closeTab = (w: Windows): WindowAction => ({ type: 'tree', action: { type: 'closeTab', pane, tab: first(w.left!.root).active } });
    expect(shutBy(two, closeTab(two))).toBeNull();
    expect(shutBy(one, closeTab(one))).toBe('left');
    expect(shutBy(two, { type: 'closeTabs', pane, tabs: first(two.left!.root).tabs.map((t) => t.id) })).toBe('left');
    expect(shutBy(two, { type: 'swap' })).toBeNull();
  });

  it('keeps clear of what lies outside a window there, a point inside it not', () => {
    const town = { left: 100, right: 1100 };
    const at = (side: 'left' | 'right', left: number, right = left) => clearAt({ town, side, wide: 480, spans: [{ left, right }] });
    expect([at('left', 100 + GAP + 480), at('left', 590, 620), at('left', 300)]).toEqual([true, false, false]);
    expect([at('right', 100, 1100 - GAP - 480), at('right', 1000)]).toEqual([true, false]);
    expect(clearAt({ town, side: 'right', wide: 480, spans: [] })).toBe(true);
  });
});

describe('a hidden window', () => {
  const two = run(NONE, show('chat:api', 'left'), show('task:7', 'right'), { type: 'width', side: 'left', w: 520 });
  const hid = run(two, { type: 'hide', side: 'left' });

  it('keeps its width out of sight, the other drawn beside its edge, and comes back at that width', () => {
    expect(wide(1200, hid)).toEqual({ left: 520, right: WIN_W });
    expect(wide(1200, run(hid, { type: 'width', side: 'right', w: 1200 })).right).toBe(1200 - 2 * GAP - EDGE);
    expect(focusIn(hid, first(hid.left!.root).id)).toBe(first(hid.right!.root).id);
    expect(wide(1200, run(hid, { type: 'unhide', side: 'left' }))).toEqual({ left: 520, right: WIN_W });
  });

  it('comes out for what it holds, and for a new thing only when no window is in view', () => {
    expect(run(hid, show('chat:api')).left?.hidden).toBe(false);
    const added = run(hid, show('task:9', 'left'));
    expect([added.left?.hidden, opens(added.right?.root)]).toEqual([true, [['task:7', 'task:9']]]);
    const both = run(hid, { type: 'hide', side: 'right' }, show('task:9', 'left'));
    expect([both.left?.hidden, both.right?.hidden, opens(both.left?.root)]).toEqual([false, true, [['chat:api', 'task:9']]]);
    expect(run(hid, put('task:9', 'left')).left?.hidden).toBe(false);
    const p = first(added.right!.root);
    const closing: WindowAction = { type: 'tree', action: { type: 'closeTab', pane: p.id, tab: p.active } };
    const gone = { ...closedIn(added, closing)!, side: 'left' as const };
    expect(run(added, closing, { type: 'reopen', closed: gone }).left?.hidden).toBe(false);
  });

  it('stays hidden beside a window that fills, which leaves its edge', () => {
    const full = run(hid, { type: 'fill', side: 'right' });
    expect(full).toMatchObject({ fill: 'right', folded: null });
    expect(wide(1200, full).right).toBe(1200 - 2 * GAP - EDGE);
    expect(run(two, { type: 'fill', side: 'left' }, { type: 'hide', side: 'left' })).toMatchObject({ fill: null, folded: null });
  });

  it('is not hidden on a phone', () => {
    const hid = run(NONE, show('a'), { type: 'hide', side: 'right' });
    expect(sheetOf(hid).right?.hidden).toBe(false);
  });
});

describe('swapping the windows', () => {
  it('trades their places, each keeping its width, a fill and a hidden one going along', () => {
    const two = run(NONE, show('chat:api', 'left'), show('task:7', 'right'), { type: 'width', side: 'left', w: 520 });
    const swapped = run(two, { type: 'fill', side: 'left' }, { type: 'swap' });
    expect([opens(swapped.left?.root), opens(swapped.right?.root)]).toEqual([[['task:7']], [['chat:api']]]);
    expect(swapped).toMatchObject({ fill: 'right', folded: 'left' });
    expect(wide(1200, run(two, { type: 'swap' }))).toEqual({ left: WIN_W, right: 520 });
    expect(run(two, { type: 'hide', side: 'right' }, { type: 'swap' }).left?.hidden).toBe(true);
  });
});
