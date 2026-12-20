import type { ShellWebTabNotice } from '@handline/app-core/shared';
import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { expect, it, vi } from 'vitest';

// The shell is there before the pages load: they read once whether it keeps the web tabs' pages.
const shell = vi.hoisted(() => {
  type Open = { partition?: string; url: string };
  const s = {
    tell: (_n: ShellWebTabNotice): void => undefined,
    tabs: [] as string[],
    on: [] as unknown[],
    open: new Map<string, Open>(),
    loads: [] as string[],
  };
  let id = 0;
  const handline = {
    api: 1,
    webPaint: async (a: { act: string; tab: string; url?: string; partition?: string }) => {
      if (a.act === 'open') s.open.set(a.tab, { partition: a.partition, url: a.url! });
      if (a.act === 'close') s.open.delete(a.tab);
      if (a.act === 'load') s.loads.push(a.url!);
      return a.act === 'open' ? { ok: true, id: ++id } : { ok: true };
    },
    onWebPaint: () => () => undefined,
    webRoute: async (a: { node: string }) => ({ ok: true, partition: `persist:preview-own-${a.node}`, sameNetworkOnly: false }),
    webTabsReady: async () => ({ ok: true }),
    onWebTabNotice: (cb: typeof s.tell) => {
      s.tell = cb;
      return () => undefined;
    },
    webTab: async (a: { tab: string; id: number | null; on?: unknown }) => {
      s.tabs.push(a.tab);
      if (a.id !== null) s.on.push(a.on);
      return { ok: true };
    },
  };
  Object.assign(window, { handline });
  Element.prototype.checkVisibility = () => true; // happy-dom has none
  return s;
});
import { dropWebPages, WebPages, WebSlot, webPage } from '#src/tools/webPages.tsx';

it("makes an agent's page blank in the session its address loads in, anew when told to, and by the person's address after", async () => {
  const box = document.createElement('div');
  document.body.append(box);
  const root = createRoot(box);
  await act(async () => root.render(<WebPages />));
  const view = () => [...shell.open.values()][0];
  const at = () => [view().partition, view().url];

  await act(async () => shell.tell({ kind: 'webtab_open', open: 'o1', agent: 'bob', url: 'http://localhost:8731/', node: 'mini' }));
  expect(at()).toEqual(['persist:preview-own-mini', 'about:blank']);
  const first = view();
  const [tab] = shell.tabs;

  await act(async () => shell.tell({ kind: 'webtab_go', open: 'o2', tab, url: 'https://example.com/', node: 'mini' }));
  expect(at()).toEqual(['persist:preview', 'about:blank']);
  expect(view()).not.toBe(first);

  // Its chat lays the tab, which names another machine: the page the agent has goes on.
  const second = view();
  const laid = <WebSlot tab={tab} url="http://localhost:8731/" on={{ cluster: '', node: 'air' }} />;
  await act(async () =>
    root.render(
      <>
        <WebPages />
        {laid}
      </>,
    ),
  );
  expect(view()).toBe(second);
  await act(async () => shell.tell({ kind: 'webtab_go', open: 'o3', tab, url: 'http://localhost:8731/', node: 'mini' }));
  expect(at()).toEqual(['persist:preview-own-mini', 'about:blank']);
  await act(async () => root.render(<WebPages />));
  const third = view();
  await act(async () =>
    root.render(
      <>
        <WebPages />
        {laid}
      </>,
    ),
  );
  expect(view()).toBe(third);
  await act(async () => shell.tell({ kind: 'webtab_go', open: 'o4', tab, url: 'https://example.com/', node: 'mini' }));

  // The agent left the tab in this Mac's own session; a localhost typed in it is the tab's machine's.
  await act(async () => void webPage(tab).load('http://localhost:8731/'));
  expect(at()).toEqual(['persist:preview-own-air', 'http://localhost:8731/']);
  await act(async () => root.unmount());
});

it("tells the shell each page's machine, waits for it before a localhost page, and goes on there when told to", async () => {
  dropWebPages(new Set(), { byPerson: false }); // the ones of the test before
  const box = document.createElement('div');
  document.body.append(box);
  const root = createRoot(box);
  const tab = 'w9';
  const show = (url: string, on: { cluster: string; node: string } | null | undefined) =>
    act(async () =>
      root.render(
        <>
          <WebPages />
          <WebSlot tab={tab} url={url} on={on} />
        </>,
      ),
    );
  const view = () => shell.open.get(tab) ?? null;
  const at = () => [view()?.partition, view()?.url];
  const air = { cluster: '', node: 'air' };

  await show('http://localhost:8731/', undefined);
  expect(view()).toBeNull();
  await show('http://localhost:8731/', air);
  expect(at()).toEqual(['persist:preview-own-air', 'http://localhost:8731/']);

  shell.on.length = 0;
  await show('https://example.com/', air);
  const page = view();
  await show('https://example.com/', undefined);
  expect(view()).toBe(page);
  await show('https://example.com/', { cluster: '', node: 'mini' });
  await show('https://example.com/', null);
  expect(view()).toBe(page);
  expect(shell.on).toEqual([air, { cluster: '', node: 'mini' }, null]);

  await show('https://example.com/', air);
  await act(async () => shell.tell({ kind: 'webtab_move', tab, url: 'http://localhost:8731/cb', on: air }));
  expect(at()).toEqual(['persist:preview-own-air', 'http://localhost:8731/cb']);
  const moved = view();
  expect(moved).not.toBe(page);

  // Its page is on the address already: Try again, or the address typed again, loads it.
  await act(async () => void webPage(tab).load('http://localhost:8731/cb'));
  await act(async () => shell.tell({ kind: 'webtab_move', tab, url: 'http://localhost:8731/cb', on: air }));
  await show('http://localhost:8731/cb', air);
  expect(shell.loads).toEqual(['http://localhost:8731/cb', 'http://localhost:8731/cb']);
  expect(view()).toBe(moved);

  // Its agent, now on another machine, goes on in the page as it is.
  shell.on.length = 0;
  await act(async () => shell.tell({ kind: 'webtab_go', open: 'o1', tab, url: 'https://example.com/', node: 'mini', stays: true }));
  expect(view()).toBe(moved);
  expect(shell.on).toEqual([{ cluster: '', node: 'mini' }]);
  await act(async () => root.unmount());
});
