import { test } from 'node:test';
import assert from 'node:assert/strict';
import { WindowCalls, type WindowDeps } from '#src/window-calls.ts';
import { MAIN, TabWindows } from '#src/window-tabs.ts';

const origin = 'http://127.0.0.1:5000';
const from = (id: number, url = `${origin}/`) => ({ senderFrame: { url, parent: null }, sender: { id } });
const rect = (x: number, y: number) => ({ x, y, width: 500, height: 400 });

function setup() {
  const log: string[] = [];
  const reg = new TabWindows();
  const sides: Record<string, number> = { main: 1 };
  const place: Record<string, ReturnType<typeof rect>> = { main: rect(0, 0) };
  const deps: WindowDeps = {
    idOf: (c) => Object.keys(sides).find((id) => sides[id] === c) ?? null,
    create: (id, at) => {
      log.push(`create ${id} ${at ? `${at.x},${at.y}` : 'offset'}`);
      sides[id] = 10 + Object.keys(sides).length;
      place[id] = rect(at?.x ?? 40, at?.y ?? 40);
    },
    discard: (id) => {
      log.push(`discard ${id}`);
      delete sides[id];
      delete place[id];
    },
    bounds: () => Object.entries(place),
    changed: () => log.push('changed'),
    focus: (id) => log.push(`focus ${id}`),
  };
  return { calls: new WindowCalls(origin, reg, deps), reg, log, sides };
}

test('a page opens a window for its tabs at a drop point, else offset', () => {
  const { calls, reg, log } = setup();
  assert.deepEqual(calls.open(from(1), { tabs: ['a'], at: { x: 900, y: 50 } }), { ok: true, window: 'w1' });
  assert.deepEqual(calls.open(from(1), { tabs: ['b'] }), { ok: true, window: 'w2' });
  assert.deepEqual(log, ['create w1 900,50', 'changed', 'create w2 offset', 'changed']);
  assert.equal(reg.ownerOf('a'), 'w1');
});

test('calls from outside the app window or with the wrong arguments are refused', () => {
  const { calls, reg } = setup();
  assert.equal(calls.open(from(1, 'https://evil.example/'), { tabs: ['a'] }).ok, false);
  assert.equal(calls.open(from(99), { tabs: ['a'] }).ok, false); // a page that is no window of the app
  assert.equal(calls.open(from(1), { tabs: [] }).ok, false);
  assert.equal(calls.open(from(1), { tabs: ['a'], at: { x: 'z', y: 1 } }).ok, false);
  assert.equal(calls.open(from(1), { tabs: ['a'], extra: 1 }).ok, false);
  assert.equal(calls.move(from(1), { tabs: ['a'], to: 5 }).ok, false);
  assert.equal(calls.move(from(1), { tabs: ['a'], to: 'w9' }).ok, false);
  assert.deepEqual(reg.ids(), []);
});

test('a window leaves with its last tab moved away', () => {
  const { calls, reg, log } = setup();
  calls.open(from(1), { tabs: ['a'] });
  log.length = 0;
  assert.deepEqual(calls.move(from(11), { tabs: ['a'], to: MAIN }), { ok: true });
  assert.deepEqual(log, ['discard w1', 'changed', 'focus main']);
  assert.equal(reg.ownerOf('a'), MAIN);
});

test('a window the person closes sends its tabs back, once', () => {
  const { calls, reg, log } = setup();
  calls.open(from(1), { tabs: ['a', 'b'] });
  log.length = 0;
  calls.closed('w1');
  calls.closed('w1');
  assert.deepEqual(log, ['changed']);
  assert.deepEqual(reg.view(MAIN).away, []);
});

test('a dragged tab let go outside every window opens a new one there', () => {
  const { calls, reg } = setup();
  assert.deepEqual(calls.drop(from(1), { tabs: ['a'], at: { x: 2000, y: 300 } }), { ok: true, where: 'opened', window: 'w1' });
  assert.equal(reg.ownerOf('a'), 'w1');
});

test('a tab let go over another window moves there; over its own window it stays', () => {
  const { calls, reg } = setup();
  calls.open(from(1), { tabs: ['a'], at: { x: 900, y: 50 } });
  calls.open(from(1), { tabs: ['b'], at: { x: 1500, y: 50 } });
  assert.deepEqual(calls.drop(from(1), { tabs: ['c'], at: { x: 950, y: 100 } }), { ok: true, where: 'moved', window: 'w1' });
  assert.equal(reg.ownerOf('c'), 'w1');
  assert.deepEqual(calls.drop(from(1), { tabs: ['d'], at: { x: 50, y: 100 } }), { ok: true, where: 'stay', window: MAIN });
  assert.equal(reg.ownerOf('d'), MAIN);
  assert.equal(calls.drop(from(1), { tabs: ['d'] }).ok, false);
});

test('tabs that are gone leave their window, which closes when none is left', () => {
  const { calls, reg, log } = setup();
  calls.open(from(1), { tabs: ['a'] });
  log.length = 0;
  assert.deepEqual(calls.forget(from(11), ['a']), { ok: true });
  assert.deepEqual(log, ['discard w1', 'changed']);
  assert.deepEqual(reg.ids(), []);
});

test('a page reads its own view', () => {
  const { calls } = setup();
  calls.open(from(1), { tabs: ['a'] });
  assert.deepEqual(calls.view(from(11)), { ok: true, id: 'w1', main: false, tabs: ['a'], away: ['a'] });
  assert.deepEqual(calls.view(from(1)), { ok: true, id: MAIN, main: true, tabs: [], away: ['a'] });
});
