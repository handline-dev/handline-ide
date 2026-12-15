import type { ShellWebTabNotice } from '@handline/app-core/shared';
import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { expect, it, vi } from 'vitest';

// The shell is there before the pages load: they read once whether it draws webviews.
const shell = vi.hoisted(() => {
  const s = { tell: (_n: ShellWebTabNotice): void => undefined, tabs: [] as string[] };
  const handline = {
    api: 1,
    webview: true,
    webRoute: async (a: { node: string }) => ({ ok: true, partition: `persist:preview-own-${a.node}`, sameNetworkOnly: false }),
    webTabsReady: async () => ({ ok: true }),
    onWebTabNotice: (cb: typeof s.tell) => {
      s.tell = cb;
      return () => undefined;
    },
    webTab: async (a: { tab: string }) => {
      s.tabs.push(a.tab);
      return { ok: true };
    },
  };
  Object.assign(window, { handline });
  Element.prototype.checkVisibility = () => true; // happy-dom has none
  return s;
});
import { WebPages, WebSlot, webPage } from '#src/tools/webPages.tsx';

it("makes an agent's page blank in the session its address loads in, anew when told to, and by the person's address after", async () => {
  const box = document.createElement('div');
  document.body.append(box);
  const root = createRoot(box);
  await act(async () => root.render(<WebPages />));
  const view = () => document.querySelector('webview')!;
  const at = () => [view().getAttribute('partition'), view().getAttribute('src')];
  const ready = (id: number) => {
    Object.assign(view(), { getWebContentsId: () => id, loadURL: async () => undefined });
    view().dispatchEvent(new Event('dom-ready'));
  };

  await act(async () => shell.tell({ kind: 'webtab_open', open: 'o1', agent: 'bob', url: 'http://localhost:8731/', node: 'mini' }));
  expect(at()).toEqual(['persist:preview-own-mini', 'about:blank']);
  const first = view();
  ready(1);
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
  ready(2);
  await act(async () => void webPage(tab).load('http://localhost:8731/'));
  expect(at()).toEqual(['persist:preview-own-air', 'http://localhost:8731/']);
  await act(async () => root.unmount());
});
