import type { ShellWebTabNotice } from '@handline/app-core/shared';
import { act, useReducer } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

// The desktop shell is there before the pages load: they read once whether it keeps the web tabs' pages.
const shell = vi.hoisted(() => {
  const s = { tell: (_n: ShellWebTabNotice): void => undefined, open: new Map<string, { partition?: string; url: string }>() };
  let id = 0;
  const handline = {
    api: 1,
    webPaint: async (a: { act: string; tab: string; url?: string; partition?: string }) => {
      if (a.act === 'open') s.open.set(a.tab, { partition: a.partition, url: a.url! });
      if (a.act === 'close') s.open.delete(a.tab);
      return a.act === 'open' ? { ok: true, id: ++id } : { ok: true };
    },
    onWebPaint: () => () => undefined,
    webRoute: async (a: { node: string }) => ({ ok: true, partition: `own-${a.node}`, sameNetworkOnly: false }),
    webTabsReady: async () => ({ ok: true }),
    onWebTabNotice: (cb: typeof s.tell) => {
      s.tell = cb;
      return () => undefined;
    },
    webTab: async () => ({ ok: true }),
  };
  Object.assign(window, { handline });
  Element.prototype.checkVisibility = () => true; // happy-dom has none
  return s;
});
// bob runs on another Mac, ann on the master.
vi.mock('@handline/app-data', async (original) => ({
  ...(await original<object>()),
  useNameOf: () => (k: string) => k,
  useTagOf: () => (k: string) => k,
  useAgents: () => ({
    data: {
      agents: [
        { key: 'ann', servers: [] },
        { key: 'bob', servers: [], held_on: { node: 'mini', machine: 'mini', silent_since: null } },
      ],
    },
  }),
  useRead: () => ({ data: { nodes: [{ id: 'air', name: 'air', self: true }] } }),
  useSettings: () => ({ data: { values: {} } }),
  useWrite: () => ({ mutate: () => undefined }),
  useQueries: () => ({}),
}));
vi.mock('#src/layout/TabDot.tsx', () => ({ dotOf: () => null }));
vi.mock('@handline/app-react', async (original) => ({
  ...(await original<object>()),
  useStore: () => ({ subscribe: () => () => undefined, unreachable: false, conn: 'open' }),
  useThisDevice: () => '',
}));
import { agentOf } from '#src/layout/screenLayout.ts';
import { closedBy, initial, panes, reduce, reopen, type Action, type Node } from '#src/layout/tree.ts';
import { WebPages } from '#src/tools/webPages.tsx';
import { Workspace } from '#src/Workspace.tsx';
import { openFrom } from '#src/layout/openFrom.ts';

const LOCAL = 'http://localhost:8731/';
const DOCS = 'https://example.com/docs';
const PAGE = `web:${LOCAL}`;
const CHAT_BOB = initial('chat:bob');
const at = { root: initial(), dispatch: (_a: Action): void => undefined };
let ui: Root;

/** The app's layout over its web pages, with the agent of the tab on screen as the shown one, as main.tsx draws it. */
function Screen({ start }: { start: Node }) {
  const [root, dispatch] = useReducer(reduce, start);
  Object.assign(at, { root, dispatch });
  const pane = panes(root)[0];
  const agent = agentOf(pane.tabs.find((t) => t.id === pane.active)?.opens);
  return (
    <>
      <WebPages />
      <Workspace root={root} agent={agent} focus={pane.id} onFocus={() => undefined} dispatch={dispatch} reopenClosed={() => undefined} />
    </>
  );
}
const tabs = () => panes(at.root).flatMap((p) => p.tabs);
const active = () => tabs().find((t) => t.id === panes(at.root)[0].active)!;
/** Where each page loads: its session and its address. */
const pages = () => [...shell.open.values()].map((p) => [p.partition, p.url]);

/** What is asked of the layout by agent `agent`'s pane: a link pressed in its chat. */
const ask = (root: Node, agent: string | null, opens: string) => {
  const sent: Action[] = [];
  const ctx = { root, agent, dispatch: (a: Action) => void sent.push(a), nameOf: (k: string) => k, focus: () => undefined };
  openFrom(ctx, { from: panes(root)[0].id, bare: opens });
  return sent;
};
const opened = (root: Node, agent: string | null, opens: string) => ask(root, agent, opens).reduce(reduce, root);
const press = (url: string) => act(async () => shell.tell({ kind: 'webtab_open_link', tab: active().id, url }));

beforeEach(() => localStorage.clear());

describe('a new-tab link in a web page', () => {
  beforeEach(() => {
    const box = document.createElement('div');
    document.body.append(box);
    ui = createRoot(box);
  });
  afterEach(() => act(() => ui.unmount()));

  it("opens a localhost address on the machine of its page's agent, and the same link again brings that tab up", async () => {
    await act(async () => ui.render(<Screen start={opened(initial('chat:ann'), 'bob', `web:${DOCS}`)} />));
    await press(LOCAL);
    expect(pages()).toContainEqual(['own-mini', LOCAL]);
    const first = active().id;
    await act(async () => at.dispatch({ type: 'select', pane: panes(at.root)[0].id, tab: tabs()[1].id }));
    await press(LOCAL);
    expect(active().id).toBe(first);
    expect(tabs()).toHaveLength(3);
  });

  it('stays on this Mac from a page no agent opened', async () => {
    const page = initial(`web:https://example.com/`, 'Web');
    await act(async () => ui.render(<Screen start={opened(page, null, `web:${DOCS}`)} />));
    await press(LOCAL);
    expect(pages()).toContainEqual(['persist:preview', LOCAL]);
    expect(active().from).toBeNull();
  });

  it("dragged out of an agent's pane opens on that agent's machine wherever it is dropped", async () => {
    await act(async () => ui.render(<Screen start={initial(`web:${DOCS}`)} />));
    const data = JSON.stringify({ open: { opens: PAGE, title: '', from: 'bob' } });
    const drop = Object.assign(new Event('drop', { bubbles: true }), {
      dataTransfer: { types: ['application/x-handline-tab'], getData: () => data },
      clientX: 0,
      clientY: 0,
    });
    await act(async () => document.querySelector(`[data-pane] .\\@container`)!.dispatchEvent(drop));
    expect(pages()).toContainEqual(['own-mini', LOCAL]);
  });
});

describe('a localhost address open already', () => {
  it('is another tab for another agent, and any other address is one tab for all', () => {
    const mine = opened(CHAT_BOB, null, PAGE);
    expect(ask(mine, 'bob', PAGE).map((a) => a.type)).toEqual(['open']);
    const both = opened(mine, 'bob', PAGE);
    expect(panes(both)[0].tabs.map((t) => t.from)).toEqual([undefined, null, 'bob']);
    for (const [agent, i] of [
      [null, 1],
      ['bob', 2],
    ] as const) {
      const up = panes(opened(both, agent, PAGE))[0];
      expect([up.tabs.length, up.tabs[i].id === up.active], String(agent)).toEqual([3, true]);
    }
    expect(ask(opened(mine, null, `web:${DOCS}`), 'bob', `web:${DOCS}`).map((a) => a.type)).toEqual(['show']);
  });

  it('is of the agent it was given to since it opened', () => {
    const root = opened(initial('chat:ann'), null, PAGE);
    localStorage.setItem(`web:tab/${panes(root)[0].active}/from`, '"bob"');
    expect(ask(root, 'bob', PAGE).map((a) => a.type)).toEqual(['show']);
    expect(ask(root, null, PAGE).map((a) => a.type)).toEqual(['open']);
  });

  it("opens again after a close as its own agent's, beside another's on the same address", () => {
    const both = opened(opened(CHAT_BOB, null, PAGE), 'ann', PAGE);
    const pane = panes(both)[0];
    localStorage.setItem(`web:tab/${pane.active}/from`, '"bob"'); // given to bob since
    const close: Action = { type: 'closeTab', pane: pane.id, tab: pane.active };
    const closed = closedBy(both, reduce(both, close), close)!;
    localStorage.clear();
    const back = reopen(reduce(both, close), closed, pane.id);
    expect(panes(back)[0].tabs.map((t) => t.from)).toEqual([undefined, null, 'bob']);
  });

  it("a page made already for an agent is asked for as that agent's", () => {
    const tab = 'made';
    localStorage.setItem(`web:tab/${tab}/from`, '"bob"');
    const root = opened(CHAT_BOB, null, PAGE);
    const sent: Action[] = [];
    const ctx = { root, agent: 'ann', dispatch: (a: Action) => void sent.push(a), nameOf: (k: string) => k, focus: () => undefined };
    openFrom(ctx, { from: panes(root)[0].id, bare: PAGE, how: 'side', made: { id: tab } });
    expect(sent).toMatchObject([{ type: 'open', id: tab, from: 'bob' }]);
  });

  it("in a joined cluster's page, a new-tab link leaves the page up", () => {
    const root = initial(`@c1/web:${DOCS}`);
    expect(ask(root, null, `@c1/${PAGE}`).map((a) => a.type)).toEqual(['open']);
  });

  it("of another cluster's agent is no agent's here", () => {
    const own = (agent: string, opens: string) => ask(initial('tasks'), agent, opens).map((a) => 'from' in a && a.from)[0];
    expect(own('@c1/bob', `@c1/${PAGE}`)).toBe('bob');
    expect(own('@c1/bob', PAGE)).toBeNull();
  });
});
