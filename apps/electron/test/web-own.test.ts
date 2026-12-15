import { test } from 'node:test';
import assert from 'node:assert/strict';
import { OwnGuard, type PageRequest } from '#src/web-own.ts';

function setup(toldMs?: number) {
  const moved: [number, string][] = [];
  const guard = new OwnGuard({ move: (id, url) => void moved.push([id, url]) }, toldMs);
  const request = (url: string, r: Partial<PageRequest>): PageRequest => ({
    url,
    method: 'GET',
    resourceType: 'xhr',
    webContentsId: 3,
    ...r,
  });
  /** Whether each request went (true), was cancelled (false), or waits (null). */
  const own = (url: string, r: Partial<PageRequest> = {}) => {
    const got: { went: boolean | null } = { went: null };
    guard.own(request(url, r), (a) => void (got.went = !a.cancel));
    return got;
  };
  const machine = (url: string, r: Partial<PageRequest> = {}) => {
    const got: { went: boolean | null } = { went: null };
    guard.machine(request(url, r), (a) => void (got.went = !a.cancel));
    return got;
  };
  return { guard, moved, own, machine };
}
const main = { resourceType: 'mainFrame' };

test("another machine's page in this Mac's session moves there for an own address it goes to, and any other request for one is cancelled", () => {
  const t = setup();
  t.guard.told(3, { away: true });
  assert.equal(t.own('https://example.com/', main).went, true);
  assert.equal(t.own('http://localhost:8731/cb?code=s3cret', main).went, false);
  assert.deepEqual(t.moved, [[3, 'http://localhost:8731/cb?code=s3cret']]);
  assert.deepEqual(t.guard.refused(3), [], 'it goes on: nothing was refused');

  assert.equal(t.own('http://localhost:8731/cb?code=s3cret', { ...main, method: 'POST' }).went, false);
  for (const resourceType of ['subFrame', 'xhr', 'script']) assert.equal(t.own('http://127.0.0.1:8731/a', { resourceType }).went, false);
  assert.equal(t.own('ws://localhost:8731/hmr', { resourceType: 'webSocket' }).went, false);
  assert.equal(t.own('http://0.0.0.0:8731/', { resourceType: 'image' }).went, false);
  assert.equal(t.moved.length, 1);
  const lines = t.guard.refused(3);
  assert.equal(lines.length, 6);
  assert.match(lines[0], /^Refused http:\/\/localhost:8731\/cb: .*hl browser open http:\/\/localhost:8731\/cb opens it from there$/);
  assert.match(lines[5], /^Refused http:\/\/0\.0\.0\.0:8731\/: .*http:\/\/127\.0\.0\.1:8731\/ does$/);

  t.own('http://0.0.0.0:8731/', main);
  assert.equal(t.moved.length, 1, "its machine's session does not carry it either");
  assert.equal(t.guard.refused(3).length, 1, 'the page before it left its own lines');
  t.own('https://example.com/', main);
  assert.deepEqual(t.guard.refused(3), []);
});

test("this Mac's own tab reaches its addresses, and so does a worker, which names no page", () => {
  const t = setup();
  t.guard.told(3, { away: false });
  assert.equal(t.own('http://localhost:8731/', main).went, true);
  assert.equal(t.own('http://0.0.0.0:8731/').went, true);
  assert.equal(t.own('http://localhost:8731/', { webContentsId: undefined }).went, true);
  t.guard.told(3, { away: true });
  assert.equal(t.own('http://localhost:8731/a').went, false, "the tab's agent moved to another machine");
});

test("a popup is its opener's tab's: never moved, and what it is refused is its tab's to read", () => {
  const t = setup();
  t.guard.told(3, { away: true });
  t.guard.popup(3, 8);
  t.guard.popup(8, 9);
  assert.equal(t.own('http://localhost:8731/cb', { ...main, webContentsId: 9 }).went, false);
  assert.deepEqual(t.moved, []);
  assert.equal(t.guard.refused(3).length, 1);
});

test("a request before the window says its page's machine waits for it, and is cancelled when it never comes", async () => {
  const t = setup(20);
  const here = t.own('http://localhost:8731/', { webContentsId: 4 });
  const there = t.own('http://localhost:8731/a');
  const popup = t.own('http://localhost:8731/b', { webContentsId: 8 });
  const never = t.own('http://localhost:8731/c', { webContentsId: 5 });
  assert.equal(t.own('https://example.com/', { webContentsId: 5 }).went, true, 'a public address waits for nothing');
  t.guard.told(4, { away: false });
  t.guard.told(3, { away: true });
  assert.equal(popup.went, null);
  t.guard.popup(3, 8);
  assert.deepEqual([here.went, there.went, popup.went, never.went], [true, false, false, null]);
  await new Promise((r) => setTimeout(r, 40));
  assert.equal(never.went, false);
  assert.match(t.guard.refused(5)[0], /^Refused http:\/\/localhost:8731\/c: .* did not say in time/);
});

test("a machine's session carries every own address but the wildcard ones, whose loopback one it names", () => {
  const t = setup();
  for (const u of [
    'http://localhost:8731/',
    'http://127.1:8731/',
    'http://[::1]:8731/',
    'http://[::ffff:127.0.0.1]:8731/',
    'https://example.com/',
  ])
    assert.equal(t.machine(u, main).went, true, u);
  for (const u of ['http://0.0.0.0:8731/', 'http://0:8731/', 'http://[::ffff:0.0.0.0]:8731/', 'http://[::]:8731/'])
    assert.equal(t.machine(u).went, false, u);
  assert.equal(t.machine('http://0.0.0.0/', { webContentsId: undefined }).went, false, "a worker's too");
  const uses = t.guard.refused(3).map((l) => / (?<use>\S+) does$/.exec(l)?.groups?.use);
  assert.deepEqual(uses, ['http://127.0.0.1:8731/', 'http://127.0.0.1:8731/', 'http://127.0.0.1:8731/', 'http://[::1]:8731/']);
});
