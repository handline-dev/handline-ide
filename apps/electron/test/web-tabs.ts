// A WebTabs with its page, daemon and window faked, for the tests of it.
import assert from 'node:assert/strict';
import type { WebSocket } from 'ws';
import { WebTabs, type TabPage } from '#src/web-tabs.ts';

export const ORIGIN = 'http://127.0.0.1:5000';
export const host = {};
export const caller = { senderFrame: { url: `${ORIGIN}/`, parent: null }, sender: host };

/** The tabs over a fake page (id 3) and the one the window makes in its place (5), keeping what they asked of the rest. */
export function setup() {
  const on = new Map<string, Set<() => void>>();
  const s = { url: 'https://example.com/', title: 'Example', destroyed: false, back: false, forward: false, loading: false };
  const moves: string[] = [];
  const page = {
    id: 3,
    isDestroyed: () => s.destroyed,
    getURL: () => s.url,
    getTitle: () => s.title,
    isLoading: () => s.loading,
    navigationHistory: {
      canGoBack: () => s.back,
      canGoForward: () => s.forward,
      goBack: () => void moves.push('back'),
      goForward: () => void moves.push('forward'),
    },
    reload: () => void moves.push('reload'),
    stop: () => void moves.push('stop'),
    loadURL: (url: string) => {
      moves.push(url);
      return new Promise(() => undefined);
    },
    on: (ev: string, f: () => void) => void (on.get(ev) ?? on.set(ev, new Set()).get(ev)!).add(f),
    removeListener: (ev: string, f: () => void) => void on.get(ev)?.delete(f),
  } as unknown as TabPage;
  const emit = (ev: string, input?: { type: string }) =>
    [...(on.get(ev) ?? [])].forEach((f) => (f as (e: unknown, i?: unknown) => void)({}, input));
  const calls: [string, Record<string, unknown>][] = [];
  const served: string[] = [];
  const forwarded: string[] = [];
  const notices: unknown[] = [];
  const joined: [number, unknown][] = [];
  const dialled: string[] = [];
  const asked: [number, string, string][] = [];
  const session = { right: true }; // whether the page is in the session an address loads in
  const machines: [number, unknown][] = []; // the machine the window said each page's localhost is on
  const agentActs = { on: false };
  const scripts: string[] = [];
  const focus = { password: false }; // whether the page's focused field is a password field
  (page as unknown as { executeJavaScript: (c: string) => Promise<boolean> }).executeJavaScript = async (c) => {
    scripts.push(c);
    return focus.password;
  };
  const touched: number[] = [];
  const pictured = { on: 0, off: 0 };
  const inputs: unknown[] = [];
  const byWatch: boolean[] = []; // whether each input the page fires is told apart as a watch's
  Object.assign(page, {
    mainFrame: { framesInSubtree: [{ processId: 1, parent: null }] },
    beginFrameSubscription: () => void pictured.on++,
    endFrameSubscription: () => void pictured.off++,
    capturePage: async () => ({
      isEmpty: () => false,
      getSize: () => ({ width: 800, height: 600 }),
      resize: () => assert.fail('a page in its own units is not scaled'),
      toJPEG: () => Buffer.from('jpg'),
    }),
    sendInputEvent: (e: { type: string }) => {
      inputs.push(e);
      byWatch.push(tabs.watchInput(page));
      emit(e.type.startsWith('key') ? 'before-input-event' : 'before-mouse-event', e);
    },
    insertText: async (text: string) => void inputs.push({ text }),
    debugger: {
      attached: false,
      isAttached() {
        return this.attached;
      },
      attach() {
        this.attached = true;
      },
      detach() {
        this.attached = false;
      },
      on: () => undefined,
      removeListener: () => undefined,
      sendCommand: async (method: string) => (method === 'Runtime.evaluate' ? { result: { value: true } } : {}),
    },
  });
  const remade = { ...page, id: 5 } as TabPage; // the page the window makes in its place
  const views: unknown[] = []; // each view a device laid a tab out at (null: let go), and how it came
  const tabs = new WebTabs(ORIGIN, {
    page: (id) => (id === 3 ? page : id === 5 ? remade : null),
    host: () => host,
    endpoints: {
      serve: async () => {
        served.push('serve');
        return 'http://127.0.0.1:4100/tok';
      },
      drop: () => void served.push('drop'),
      acting: () => agentActs.on,
      personActed: (p) => void touched.push(p.id),
      join: (p, ws) => {
        joined.push([p.id, ws]);
        return true;
      },
    },
    call: async (method, params) => void calls.push([method, params]),
    dial: async (id) => {
      dialled.push(id);
      return { close: () => undefined, id } as unknown as WebSocket;
    },
    node: () => 'mini',
    inSession: async (p, url, node) => {
      asked.push([p.id, url, node]);
      return session.right;
    },
    away: (node) => node === 'air',
    told: (p, on) => void machines.push([p.id, on]),
    forward: (n) => {
      forwarded.push(n.kind);
      notices.push(n);
    },
    view: (tab, view, by) => void views.push([tab, view, by]),
    scale: () => 1,
    clip: async () => ({ text: '', html: '' }),
  });
  const told = () => calls.map(([m, p]) => [m, p.tab, p.url, p.title, p.endpoint]);
  return {
    tabs,
    views,
    s,
    emit,
    calls,
    served,
    forwarded,
    notices,
    joined,
    dialled,
    asked,
    session,
    remade,
    agentActs,
    scripts,
    focus,
    touched,
    pictured,
    inputs,
    byWatch,
    moves,
    told,
    machines,
    listeners: () => [...on.values()].reduce((n, x) => n + x.size, 0),
  };
}
