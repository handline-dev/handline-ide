import { test } from 'node:test';
import assert from 'node:assert/strict';
import { isMouse, mouseTo } from '#src/web-paint/frame-mouse.ts';
import type { FramedPage } from '#src/web-paint/frames.ts';
import { payFrame } from '#test/fake-frames.ts';

const MOUSE = 'Input.dispatchMouseEvent';

/** A page with a frame from another site from 100 down; `given` is each input event and the session it went to. */
function framed() {
  const given: [to: string, type: unknown, x: unknown, y: unknown][] = [];
  const s = { closed: false, silent: false, stuck: false };
  const page: FramedPage = {
    mainFrame: { framesInSubtree: payFrame.frames },
    debugger: {
      async sendCommand(method, params = {}, session) {
        const p = params as Record<string, unknown>;
        if (session && s.closed) throw new Error('Session with given id not found.');
        if (isMouse(method)) given.push([session ?? 'page', p.type, p.x, p.y]);
        return (s.silent && !session) || (s.stuck && session) ? new Promise(() => undefined) : payFrame.answer(method, p, session);
      },
    },
  };
  const give = async (
    type: string,
    [x, y]: [number, number],
    { method = MOUSE, ...more }: { method?: string; [k: string]: unknown } = {},
  ) => (await mouseTo(page, method, { type, x, y, ...more }))();
  return { give, given, s };
}

test('a press goes to the frame under it at the frame`s own point, and the one it left hears of it', async () => {
  const { give, given } = framed();
  await give('mousePressed', [10, 20]);
  await give('mousePressed', [10, 120]);
  await give('mouseWheel', [10, 130], { deltaY: 5 });
  await give('mouseMoved', [10, 30]);
  assert.deepEqual(given, [
    ['page', 'mousePressed', 10, 20],
    ['page', 'mouseMoved', 10, 120],
    ['in-pay', 'mousePressed', 10, 20],
    ['in-pay', 'mouseWheel', 10, 30],
    ['in-pay', 'mouseMoved', -1, -1],
    ['page', 'mouseMoved', 10, 30],
  ]);
});

test('a button held down, and a drag, stay where the button went down', async () => {
  const { give, given } = framed();
  await give('mousePressed', [10, 120]);
  given.length = 0;
  await give('mouseMoved', [10, 30], { buttons: 1 });
  await give('drop', [10, 40], { method: 'Input.dispatchDragEvent' });
  await give('mouseReleased', [10, 40]);
  await give('mousePressed', [10, 40]);
  given.length = 4;
  await give('mouseMoved', [10, 150], { buttons: 1 });
  assert.deepEqual(given, [
    ['in-pay', 'mouseMoved', 10, -70],
    ['in-pay', 'drop', 10, -60],
    ['in-pay', 'mouseReleased', 10, -60],
    ['in-pay', 'mouseMoved', -1, -1],
    ['page', 'mouseMoved', 10, 150],
  ]);
});

test('a release in a frame its press closed is no error', async () => {
  const { give, s } = framed();
  await give('mousePressed', [10, 120]);
  s.closed = true;
  await give('mouseReleased', [10, 120]);
});

test('a press on a page that does not say what is under it is an error, not a press in the frame before', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const { give, given, s } = framed();
  await give('mousePressed', [10, 120]);
  s.silent = true;
  const pressed = give('mousePressed', [10, 20]);
  t.mock.timers.tick(1000);
  await assert.rejects(pressed, /did not answer/);
  assert.equal(given.length, 2);
});

test('a press does not wait on the frame it left', async () => {
  const { give, given, s } = framed();
  await give('mousePressed', [10, 120]);
  s.stuck = true;
  given.length = 0;
  await give('mousePressed', [10, 20]);
  assert.deepEqual(given.at(-1), ['page', 'mousePressed', 10, 20]);
});
