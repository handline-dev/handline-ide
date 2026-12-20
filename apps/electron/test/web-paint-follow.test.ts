import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { WebPaintNotice } from '#src/web-paint/types.ts';
import { followPage, type FollowedPage } from '#src/web-paint/follow.ts';

function page() {
  const on = new Map<string, (...a: unknown[]) => void>();
  const said: WebPaintNotice[] = [];
  const p = { on: (ev: string, f: (...a: unknown[]) => void) => on.set(ev, f) } as unknown as FollowedPage;
  followPage('t', p, (n) => said.push(n));
  const fire = (ev: string, ...a: unknown[]) => on.get(ev)?.(...a);
  return { said, fire };
}
const MAIN = true;
const FRAME = false;
const FAIL = [-102, 'ERR_CONNECTION_REFUSED', 'http://localhost:1/', MAIN] as const;

test('a main-frame load that never came is told, not a stopped one, a frame in it, or a failure after the page came', () => {
  const { said, fire } = page();
  fire('did-fail-load', {}, -3, 'ERR_ABORTED', 'http://localhost:1/', MAIN);
  fire('did-fail-load', {}, -102, 'ERR_CONNECTION_REFUSED', 'http://localhost:1/', FRAME);
  assert.deepEqual(said, []);
  fire('did-navigate', {}, 'https://a.test/');
  fire('did-fail-load', {}, ...FAIL);
  fire('did-start-navigation', { isMainFrame: true, isSameDocument: true });
  fire('did-fail-load', {}, ...FAIL);
  fire('did-start-navigation', { isMainFrame: false, isSameDocument: false });
  fire('did-fail-load', {}, ...FAIL);
  assert.deepEqual(said, [{ kind: 'navigated', tab: 't', url: 'https://a.test/', main: true }]);
  fire('did-start-navigation', { isMainFrame: true, isSameDocument: false });
  fire('did-fail-load', {}, ...FAIL);
  assert.deepEqual(said.at(-1), { kind: 'failed', tab: 't', url: 'http://localhost:1/', code: -102, text: 'ERR_CONNECTION_REFUSED' });
});

test("a move within the page, its title, a find's count and its cursor are told; a frame's move is not", () => {
  const { said, fire } = page();
  fire('did-navigate-in-page', {}, 'https://a.test/#x', MAIN);
  fire('did-navigate-in-page', {}, 'https://frame.test/#y', FRAME);
  fire('page-title-updated', {}, 'A');
  fire('found-in-page', {}, { activeMatchOrdinal: 2, matches: 5 });
  fire('cursor-changed', {}, 'pointer');
  assert.deepEqual(said, [
    { kind: 'navigated', tab: 't', url: 'https://a.test/#x', main: false },
    { kind: 'title', tab: 't', title: 'A' },
    { kind: 'found', tab: 't', active: 2, count: 5 },
    { kind: 'cursor', tab: 't', cursor: 'pointer' },
  ]);
});
