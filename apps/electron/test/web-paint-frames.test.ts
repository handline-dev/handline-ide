import { test } from 'node:test';
import assert from 'node:assert/strict';
import { apart, PageFrames, within, type FrameLike } from '#src/web-paint/frames.ts';

const quad = ([x, y]: [number, number], [w, h]: [number, number]) => [x, y, x + w, y, x + w, y + h, x, y + h];

test('a frame runs apart when it, or one it is in, is in another process than the one around it', () => {
  const frame = (processId: number, parent: FrameLike | null = null): FrameLike => ({ processId, parent });
  const page = frame(1);
  assert.equal(apart(null), false);
  assert.equal(apart(page), false);
  assert.equal(apart(frame(1, page)), false);
  const other = frame(2, page);
  assert.equal(apart(other), true);
  assert.equal(apart(frame(1, other)), true); // the page's own site again, inside another's
});

test('a point is measured in the frame`s own size, past its border and scale', () => {
  const bordered = { content: quad([65, 115], [400, 200]), border: quad([50, 100], [430, 230]), width: 430, height: 230 };
  assert.deepEqual(within(bordered, { x: 85, y: 135 }), { inside: true, at: { x: 20, y: 20 } });
  assert.equal(within(bordered, { x: 55, y: 135 }).inside, false);
  const half = { content: quad([50, 100], [200, 100]), border: quad([50, 100], [200, 100]), width: 400, height: 200 };
  assert.deepEqual(within(half, { x: 60, y: 110 }), { inside: true, at: { x: 20, y: 20 } });
  const turned = { content: [100, 0, 100, 40, 80, 40, 80, 0], border: [100, 0, 100, 40, 80, 40, 80, 0], width: 40, height: 20 };
  assert.deepEqual(within(turned, { x: 95, y: 10 }), { inside: true, at: { x: 10, y: 5 } });
});

/** A page with a frame from another site at 0,100, and in it one more at 0,50. */
function page() {
  const calls: string[] = [];
  const hung = new Set<string>();
  let listed = false;
  const live = new Set<string>();
  let made = 0;
  let answer = () => {};
  const box = { content: quad([0, 100], [400, 300]), border: quad([0, 100], [400, 300]), width: 400, height: 300 };
  const inner = { content: quad([0, 50], [400, 100]), border: quad([0, 50], [400, 100]), width: 400, height: 100 };
  const own: Record<string, string> = { top: 'top', a: 'a', b: 'b' };
  const at = (session?: string) => (session ? session.split('-')[0] : 'top');
  const send = async (method: string, params: Record<string, unknown>, session?: string): Promise<unknown> => {
    calls.push(method);
    if (session && !live.has(session)) throw new Error('Session with given id not found.');
    if (hung.has(session ?? 'top')) return new Promise((r) => (answer = () => r({})));
    const frame = at(session);
    const below = frame === 'top' ? { id: 'a', top: 100, box } : frame === 'a' ? { id: 'b', top: 50, box: inner } : null;
    if (method === 'DOM.getNodeForLocation') return { backendNodeId: below && Number(params.y) >= below.top ? 2 : 1, frameId: own[frame] };
    if (method === 'DOM.describeNode') return { node: params.backendNodeId === 2 ? { frameId: below!.id } : {} };
    if (method === 'DOM.getBoxModel') return { model: below!.box };
    if (method === 'Target.getTargets') listed = true;
    if (method !== 'Target.attachToTarget') return {};
    if (!listed) throw new Error('No target with given id found');
    const sessionId = `${String(params.targetId)}-${++made}`;
    live.add(sessionId);
    return { sessionId };
  };
  return { frames: new PageFrames(send), calls, hung, answer: () => answer(), end: () => live.clear() };
}

test('the innermost frame under the mouse is attached to once, its point in its own coordinates', async () => {
  const t = page();
  assert.equal(await t.frames.under({ x: 10, y: 20 }, 1), null);
  const a = await t.frames.under({ x: 10, y: 120 }, 1);
  assert.equal(a?.session, 'a-1');
  assert.deepEqual(a.to({ x: 10, y: 120 }), { x: 10, y: 20 });
  const b = await t.frames.under({ x: 20, y: 320 }, 2); // drawn at twice the size: 10,160 in the page
  assert.equal(b?.session, 'b-2');
  assert.deepEqual(b.to({ x: 20, y: 320 }), { x: 10, y: 10 });
  assert.equal(t.calls.filter((c) => c === 'Target.attachToTarget').length, 2);
});

test('a session that ended is made anew', async () => {
  const t = page();
  await t.frames.under({ x: 10, y: 120 }, 1);
  t.end();
  assert.equal((await t.frames.under({ x: 10, y: 120 }, 1))?.session, 'a-2');
});

test('a frame that hangs is waited on once, and gets the input under the mouse all the same', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const p = page();
  await p.frames.under({ x: 10, y: 120 }, 1);
  p.hung.add('a-1');
  let late: unknown = 'waiting';
  const asked = p.frames.ask('Input.dispatchMouseEvent', {}, 'a-1').then((r) => (late = r));
  await new Promise((r) => setImmediate(r));
  assert.equal(late, 'waiting');
  t.mock.timers.tick(1000);
  await asked;
  assert.equal(late, null);
  assert.equal((await p.frames.under({ x: 10, y: 180 }, 1))?.session, 'a-1');
  const next = p.frames.ask('Input.dispatchMouseEvent', {}, 'a-1');
  t.mock.timers.tick(0);
  assert.equal(await next, null);
});

test('a page that hangs says nothing of its frames, and does again once it answers', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const p = page();
  p.hung.add('top');
  const asked = p.frames.under({ x: 10, y: 120 }, 1);
  t.mock.timers.tick(1000);
  assert.equal(await asked, undefined);
  p.hung.clear();
  assert.equal(await p.frames.under({ x: 10, y: 120 }, 1), undefined); // it still owes the first answer
  p.answer();
  await new Promise((r) => setImmediate(r));
  assert.equal((await p.frames.under({ x: 10, y: 120 }, 1))?.session, 'a-1');
});
