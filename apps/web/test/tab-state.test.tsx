import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, describe, expect, it } from 'vitest';
import { names, read, write } from '#src/persist/kv.ts';
import { kept, useKept, type KeptOptions } from '@handline/app-react';
import { tabIn } from '#src/connection/clusters.tsx';
import { laysTabs } from '#src/persist/laid.ts';
import { strayTabNames, sweepLaid, sweepTabState as sweepIds, TabId, tabIds, tabViews, viewOf } from '#src/persist/tabState.ts';
import { initial, panes, reduce, type Action, type Node, type Pane } from '#src/layout/tree.ts';

const run = (root: Node, ...actions: Action[]) => actions.reduce(reduce, root);
const tabOf = (root: Node, opens: string) =>
  panes(root)
    .flatMap((p) => p.tabs.map((t) => ({ p, t })))
    .find((x) => x.t.opens === opens)!;
const sweep = (...layouts: Node[]) => sweepIds(new Set(tabIds(layouts).split(' ')), tabViews(layouts));

/** A tab view with one held value: its text shows the value, a click sets it. */
function View({ options }: { options?: KeptOptions }) {
  const [show, setShow, clear] = useKept('show', 'open', options);
  return (
    <>
      <button type="button" onClick={() => setShow('closed')}>
        {show}
      </button>
      <hr onClick={clear} />
    </>
  );
}
const roots: Root[] = [];
/** Draws the view in tab `id`, optionally clicks it, and returns its text and a way to take it off screen. */
async function draw(
  id: string | null,
  { click = false, clear = false, options }: { click?: boolean; clear?: boolean; options?: KeptOptions } = {},
) {
  const el = document.createElement('div');
  const root = createRoot(el);
  roots.push(root);
  await act(async () =>
    root.render(
      <TabId.Provider value={id}>
        <View options={options} />
      </TabId.Provider>,
    ),
  );
  if (click) await act(async () => el.querySelector('button')!.click());
  if (clear) await act(async () => el.querySelector('hr')!.click());
  return { text: el.textContent, gone: () => act(async () => root.unmount()) };
}

/** A workspace: Chat, then Tasks and Changes beside it in a pane of their own. */
function workspace() {
  const first = initial() as Pane;
  let root = run(first, { type: 'split', pane: first.id, edge: 'right' });
  const right = panes(root)[1];
  root = run(
    root,
    { type: 'choose', pane: right.id, tab: right.tabs[0].id, opens: 'tasks', title: 'Tasks' },
    { type: 'open', opens: 'diff', title: 'Changes', to: { pane: right.id } },
  );
  return root;
}

afterEach(async () => {
  for (const r of roots.splice(0)) await act(async () => r.unmount());
  sweepIds(new Set());
  kept.clear();
  localStorage.clear();
});

describe('tab state', () => {
  it('a view drawn again in its tab finds the value it left; another tab starts fresh', async () => {
    const a = await draw('a', { click: true });
    await a.gone();
    expect((await draw('a')).text).toBe('closed');
    expect((await draw('b')).text).toBe('open');
  });

  it('names only what belongs to a tab no layout has', () => {
    expect(strayTabNames(['tab/a/show', 'tab/b/only', 'tab/b/open/x/y', 'layouts'], new Set(['a']))).toEqual([
      'tab/b/only',
      'tab/b/open/x/y',
    ]);
  });

  it('a page left for another in the same tab and opened again finds its state in the new tab', async () => {
    let root = workspace();
    const tasks = tabOf(root, 'tasks');
    await (await draw(viewOf(tasks.t, ''), { click: true })).gone();
    root = run(
      root,
      { type: 'select', pane: tasks.p.id, tab: tasks.t.id },
      { type: 'navigate', pane: tasks.p.id, opens: 'requests', title: 'Requests' },
    );
    expect(tabOf(root, 'tasks')).toBeUndefined();
    sweep(root);
    root = run(root, { type: 'navigate', pane: tasks.p.id, opens: 'tasks', title: 'Tasks' });
    const back = tabOf(root, 'tasks').t;
    expect(back.id).not.toBe(tasks.t.id);
    expect((await draw(viewOf(back, ''))).text).toBe('closed');
    expect((await draw(viewOf(back, 'other'))).text).toBe('open');
  });

  it('what a list holds is the same whichever of its rows the address names, a secret too', async () => {
    const root = run(workspace(), { type: 'show', opens: 'requests/turn:task:1', title: 'Requests' });
    const row = tabOf(root, 'requests/turn:task:1').t;
    const options = { secret: true } as const;
    await (await draw(viewOf({ ...row, opens: 'requests' }, ''), { click: true, options })).gone();
    sweep(root);
    expect((await draw(viewOf(row, ''), { options })).text).toBe('closed');
  });

  it('what is held stays bounded however many pages were opened', async () => {
    for (let i = 0; i < 600; i++) await (await draw(`|task:${i}`, { click: true })).gone();
    expect(kept.count()).toBe(500);
  });

  it('what a live tab keeps in storage stays; a gone tab takes its with it', () => {
    const root = workspace();
    const live = tabOf(root, 'tasks').t.id;
    write(`tab/${live}/url`, 'https://example.com');
    write('tab/gone-long-ago/path', 'notes.md');
    write('not-a-tab', ['x']);
    sweep(root);
    expect(names('tab/')).toEqual([`tab/${live}/url`]);
    expect(read('not-a-tab', [])).toEqual(['x']);
  });

  it('a tab the IDE and the town share keeps what it stores while either layout has it', () => {
    const ide = workspace();
    const shared = tabOf(ide, 'tasks').t.id;
    const usage = initial('usage') as Pane;
    const townOnly = usage.tabs[0].id;
    const town: Pane = { ...usage, tabs: [...usage.tabs, tabOf(ide, 'tasks').t] };
    let ideNow = ide;
    laysTabs('ide', () => [ideNow]);
    laysTabs('town', () => [town]);
    write(`tab/${shared}/url`, 'https://example.com');
    write(`tab/${townOnly}/url`, 'https://town.dev');
    ideNow = initial();
    sweepLaid();
    expect(names('tab/').sort()).toEqual([`tab/${shared}/url`, `tab/${townOnly}/url`].sort());
    laysTabs('town', () => []);
    sweepLaid();
    expect(names('tab/')).toEqual([]);
  });

  it('a container with no tab keeps its value too', async () => {
    await (await draw(null, { click: true })).gone();
    expect((await draw(null)).text).toBe('closed');
  });

  it('a value cleared on save starts fresh', async () => {
    await (await draw('a', { click: true, clear: true })).gone();
    expect((await draw('a')).text).toBe('open');
  });

  it('a persisted value outlives memory; cleared, it is gone from storage', async () => {
    await (await draw('a', { click: true, options: { persist: true } })).gone();
    kept.clear();
    expect((await draw('a', { options: { persist: true } })).text).toBe('closed');
    await (await draw('a', { clear: true, options: { persist: true } })).gone();
    expect(names('kept/')).toEqual([]);
  });

  it('a secret never reaches storage, and goes once no tab shows its view', async () => {
    let root = workspace();
    const tasks = tabOf(root, 'tasks');
    const view = viewOf(tasks.t, '')!;
    await (await draw(view, { click: true, options: { secret: true } })).gone();
    expect(Object.keys(localStorage).filter((k) => localStorage.getItem(k)?.includes('closed'))).toEqual([]);
    sweep(root);
    expect((await draw(view, { options: { secret: true } })).text).toBe('closed');
    root = run(
      root,
      { type: 'select', pane: tasks.p.id, tab: tasks.t.id },
      { type: 'navigate', pane: tasks.p.id, opens: 'requests', title: 'Requests' },
    );
    sweep(root);
    expect((await draw(view, { options: { secret: true } })).text).toBe('open');
  });

  it("a secret on a joined cluster's page stays while its tab is there, and is not kept by the same page of this Mac's", async () => {
    const options = { secret: true } as const;
    const opens = '@east/ws:w/settings';
    const root = run(workspace(), { type: 'show', opens, title: 'Settings' });
    const { tab, cluster } = tabIn(tabOf(root, opens).t);
    const view = viewOf(tab, cluster);
    await (await draw(view, { click: true, options })).gone();
    sweep(root);
    expect((await draw(view, { options })).text).toBe('closed');
    sweep(run(workspace(), { type: 'show', opens: 'ws:w/settings', title: 'Settings' }));
    expect((await draw(view, { options })).text).toBe('open');
  });

  it('a secret in Settings, which no tab shows, stays through a sweep', async () => {
    await (await draw('settings', { click: true, options: { secret: true } })).gone();
    sweep(workspace());
    expect((await draw('settings', { options: { secret: true } })).text).toBe('closed');
  });
});
