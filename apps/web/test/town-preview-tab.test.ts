import { describe, expect, it } from 'vitest';
import { panes, walkOf, type Action, type Node } from '#src/layout/tree.ts';
import { previewOf, throughPreview, withPreview } from '#src/town/previewTab.ts';
import { NONE, reduceWindows, type WindowAction, type Windows } from '#src/town/windows.ts';

const run = (w: Windows, ...actions: WindowAction[]) => actions.reduce(reduceWindows, w);
const show = (opens: string, side: 'left' | 'right'): WindowAction => ({ type: 'show', opens, title: opens, side });
const tree = (action: Action): WindowAction => ({ type: 'tree', action });
const first = (n: Node) => panes(n)[0];

describe('the nearby window as a preview tab', () => {
  const base = run(NONE, show('chat:api', 'left'), show('web:x', 'right'));
  const pane = first(base.right!.root).id;
  const w = run(base, { type: 'show', opens: 'tasks', title: 'tasks', pane });
  const was = first(w.right!.root).active;
  const p = previewOf({ id: 'near', opens: 'chat:ui', title: 'ui' }, pane);
  const id = p.tab.id;

  it('is drawn last and on top, the windows themselves left as they were', () => {
    const drawn = first(withPreview(w, p).right!.root);
    expect([drawn.tabs.map((t) => t.opens), drawn.active]).toEqual([['web:x', 'tasks', 'chat:ui'], id]);
    expect(withPreview(w, p).left).toBe(w.left);
    expect(first(w.right!.root).active).toBe(was);
  });

  it('goes on its ×, and on another tab of its bar picked', () => {
    expect(throughPreview(w, tree({ type: 'closeTab', pane, tab: id }), p)).toEqual({ act: null, shut: true });
    expect(throughPreview(w, tree({ type: 'select', pane, tab: id }), p)).toEqual({ act: null, shut: false });
    expect(throughPreview(w, tree({ type: 'select', pane, tab: was }), p).shut).toBe(true);
    const left = first(w.left!.root);
    expect(throughPreview(w, tree({ type: 'select', pane: left.id, tab: left.active }), p).shut).toBe(false);
  });

  it('goes as something else comes up in its bar, and stays as a tab under it closes', () => {
    expect(throughPreview(w, { type: 'show', opens: 'task:7', title: '7', pane }, p).shut).toBe(true);
    expect(throughPreview(w, { type: 'show', opens: 'tasks', title: 'tasks' }, p).shut).toBe(true);
    expect(throughPreview(w, { type: 'show', opens: 'chat:api', title: 'api' }, p).shut).toBe(false);
    const other = first(w.right!.root).tabs[0].id;
    expect(throughPreview(w, tree({ type: 'closeTab', pane, tab: other }), p).shut).toBe(false);
  });

  it('becomes a tab that stays when pinned or dragged, and a link followed in it opens in a tab of its own', () => {
    const pinned = throughPreview(w, tree({ type: 'keep', pane, tab: id }), p);
    expect(pinned.shut).toBe(false);
    const bar = first(run(w, pinned.act!).right!.root);
    expect([bar.tabs.map((t) => t.opens), bar.active]).toEqual([['web:x', 'tasks', 'chat:ui'], id]);
    const to = first(w.left!.root).id;
    const dragged = throughPreview(w, tree({ type: 'move', from: pane, tab: id, to: { pane: to } }), p);
    expect(panes(run(w, dragged.act!).left!.root)[0].tabs.map((t) => t.opens)).toEqual(['chat:api', 'chat:ui']);
    const aside = throughPreview(w, { type: 'place', what: { from: pane, tabs: [id], shown: id }, side: 'left' }, p);
    expect(first(run(w, aside.act!).left!.root).tabs.at(-1)).toMatchObject({ id, opens: 'chat:ui' });
    const topped = run(w, throughPreview(w, { type: 'top', side: 'right', tab: { pane, tab: id } }, p).act!);
    expect(first(topped.right!.root)).toMatchObject({ active: id, tabs: [{}, {}, { id, opens: 'chat:ui' }] });
    expect(topped).toMatchObject({ fill: 'right', left: { hidden: true } });
    const followed = throughPreview(w, tree({ type: 'navigate', pane, opens: 'task:7', title: '7' }), p);
    expect(followed.shut).toBe(true);
    expect(first(run(w, followed.act!).right!.root).tabs.map((t) => t.opens)).toEqual(['web:x', 'tasks', 'task:7']);
  });

  it('goes as a tab it would cover gets all the room: the one under it, or one of the other window', () => {
    const left = first(w.left!.root);
    const shutBy = (a: WindowAction) => throughPreview(w, a, p).shut;
    expect(shutBy({ type: 'top', side: 'right', tab: { pane, tab: was } })).toBe(true);
    expect(shutBy({ type: 'top', side: 'left', tab: { pane: left.id, tab: left.active } })).toBe(true);
    expect([shutBy({ type: 'top', side: 'left' }), shutBy({ type: 'fill', side: 'left' })]).toEqual([true, true]);
    // Its own window filled whole still shows it, and a tab that is gone fills nothing.
    expect([shutBy({ type: 'top', side: 'right' }), shutBy({ type: 'fill', side: 'right' })]).toEqual([false, false]);
    expect(shutBy({ type: 'top', side: 'right', tab: { pane, tab: 'gone' } })).toBe(false);
  });

  it('becomes a tab that stays, on what its page moved to', () => {
    const board = previewOf({ id: 'near', opens: 'ws:x', title: 'x' }, pane);
    const settings = tree({ type: 'choose', pane, tab: board.tab.id, opens: 'ws:x/settings', title: 'x' });
    const moved = throughPreview(w, settings, board);
    expect(moved.shut).toBe(true);
    const bar = first(run(w, moved.act!).right!.root);
    expect([bar.tabs.map((t) => t.opens), bar.active]).toEqual([['web:x', 'tasks', 'ws:x/settings'], board.tab.id]);
    const same = tree({ type: 'choose', pane, tab: board.tab.id, opens: 'ws:x', title: 'x' });
    expect([throughPreview(w, same, board).shut, run(w, throughPreview(w, same, board).act!)]).toEqual([false, w]);
    const other = tree({ type: 'choose', pane, tab: was, opens: 'tasks', title: 'tasks' });
    expect(throughPreview(w, other, board)).toEqual({ act: other, shut: false });
  });

  it('goes Back from a row chosen in it to the list it was on', () => {
    const desk = previewOf({ id: 'desk:x', opens: 'requests', title: 'Your desk' }, pane);
    const chosen = tree({ type: 'choose', pane, tab: desk.tab.id, opens: 'requests/task:1', title: 'Requests' });
    const after = first(run(w, throughPreview(w, chosen, desk).act!).right!.root);
    const back = first(run(w, throughPreview(w, chosen, desk).act!, tree(walkOf(after, -1)!)).right!.root);
    expect(back.tabs.at(-1)).toMatchObject({ id: desk.tab.id, opens: 'requests' });
    expect(back.active).toBe(desk.tab.id);
  });
});
