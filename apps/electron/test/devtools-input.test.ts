import { test } from 'node:test';
import assert from 'node:assert/strict';
import { devtoolsEvent, devtoolsInput, InputMarks, type InputPage } from '#src/devtools-input.ts';
import { fakeFrames } from '#test/fake-frames.ts';

test('a drag, a wheel and a typed key go as DevTools has them', () => {
  assert.deepEqual(devtoolsEvent({ type: 'mouseMove', x: 3, y: 4, modifiers: ['shift', 'leftbuttondown'] }), {
    method: 'Input.dispatchMouseEvent',
    params: { type: 'mouseMoved', x: 3, y: 4, modifiers: 8, buttons: 1, button: 'left' },
    fires: 'mouseMove',
  });
  assert.equal(devtoolsEvent({ type: 'mouseMove', x: 3, y: 4 }).params.button, 'none');
  assert.deepEqual(devtoolsEvent({ type: 'mouseWheel', x: 1, y: 2, deltaX: 0, deltaY: -30 }).params, {
    type: 'mouseWheel',
    x: 1,
    y: 2,
    modifiers: 0,
    buttons: 0,
    deltaX: -0,
    deltaY: 30,
  });
  assert.deepEqual(devtoolsEvent({ type: 'keyDown', keyCode: 'Delete' }).params, {
    type: 'rawKeyDown',
    modifiers: 0,
    key: 'Delete',
    code: 'Delete',
    windowsVirtualKeyCode: 46,
  });
  assert.deepEqual(devtoolsEvent({ type: 'char', keyCode: 'x' }).params, { type: 'char', modifiers: 0, text: 'x' });
});

/** A page and what it was given its own way; `frames` answers for it over DevTools. */
function setup(frames = fakeFrames()) {
  const own: unknown[] = [];
  const page = {
    id: 1,
    isDestroyed: () => false,
    focusedFrame: null,
    hostWebContents: null,
    on: () => undefined,
    removeListener: () => undefined,
    sendInputEvent: (e: unknown) => void own.push(e),
    insertText: async (text: string) => void own.push(text),
  } as unknown as InputPage;
  const marks = new InputMarks();
  const clip = async () => ({ text: 'clip', html: '' });
  const input = devtoolsInput(page, { send: frames.send, marks, pages: () => [], clip });
  return { page, own, marks, input, ...frames };
}

test('a mark a page never answers ends by itself', async () => {
  const { page, marks, input } = setup();
  await input.sendInputEvent({ type: 'keyDown', keyCode: 'a' });
  assert.equal(marks.has(page), true);
  await new Promise((r) => setTimeout(r, 1100));
  assert.equal(marks.has(page), false);
});

test('keys and text go the page’s own way, never over its DevTools, which takes them to the window’s focus', async () => {
  const { input, own, asked } = setup(fakeFrames({ focus: [{ id: 'same-site' }] }));
  await input.sendInputEvent({ type: 'keyDown', keyCode: 'a' });
  await input.insertText('hi');
  await input.insertText('');
  await input.paste();
  assert.deepEqual(own, [{ type: 'keyDown', keyCode: 'a' }, 'hi']);
  assert.equal(asked.filter((a) => a.method.startsWith('Input.')).length, 0);
  assert.match(String(asked.at(-1)?.params.expression), /"text":"clip"/);
});

test('in a frame from another site they go over that frame’s own session, which is let go of after', async () => {
  const f = setup(fakeFrames({ focus: [{ id: 'same-site' }, { id: 'other', otherSite: true }, { id: 'deeper' }] }));
  await f.input.sendInputEvent({ type: 'keyDown', keyCode: 'a' });
  await f.input.insertText('hi');
  await f.input.selectAll();
  assert.deepEqual(f.own, []);
  const given = f.asked.filter((a) => a.method.startsWith('Input.'));
  assert.deepEqual(
    given.map((a) => [a.method, a.session]),
    [
      ['Input.dispatchKeyEvent', 'in-other'],
      ['Input.insertText', 'in-other'],
      ['Input.dispatchKeyEvent', 'in-other'],
    ],
  );
  const count = (method: string) => f.asked.filter((a) => a.method === method).length;
  assert.equal(count('Target.attachToTarget'), 3);
  assert.equal(count('Target.detachFromTarget'), 3);
  assert.deepEqual(f.asked.at(-1)?.params.autoAttach, false);
});

test('a mouse move or release leaves the focus alone: a person who presses in the page meanwhile stays there', async () => {
  const { page, input } = setup();
  const given: unknown[] = [];
  Object.assign(page, { hostWebContents: { isDestroyed: () => false, sendInputEvent: (e: unknown) => given.push(e) }, focusedFrame: {} });
  await input.sendInputEvent({ type: 'mouseMove', x: 1, y: 1 });
  await input.sendInputEvent({ type: 'mouseUp', x: 1, y: 1, button: 'left', clickCount: 1 });
  assert.deepEqual(given, []);
});

test('an input given up while the page was busy is not given later', async () => {
  const { page, own, marks, send } = setup();
  const check = () => {
    throw new Error('given up');
  };
  const input = devtoolsInput(page, { send, marks, pages: () => [], clip: async () => ({ text: '', html: '' }), check });
  await assert.rejects(async () => input.sendInputEvent({ type: 'keyDown', keyCode: 'a' }), /given up/);
  assert.deepEqual(own, []);
});

test('a paste nothing in the page took is an error', async () => {
  await assert.rejects(async () => setup(fakeFrames({ took: () => false })).input.paste(), /nothing in the page took the paste/);
});

test('a key or text the page did not take is an error; one that moved the page on is not', async () => {
  const lost = setup(fakeFrames({ took: () => false }));
  await assert.rejects(async () => lost.input.sendInputEvent({ type: 'keyDown', keyCode: 'a' }), /the key did not reach the page/);
  await assert.rejects(lost.input.insertText('hi'), /the text did not reach the page/);
  await lost.input.sendInputEvent({ type: 'keyUp', keyCode: 'a' });
  let n = 0;
  const gone = fakeFrames({
    took: () => {
      if (n++) throw new Error('Cannot find context with specified id');
    },
  });
  await setup(gone).input.sendInputEvent({ type: 'keyDown', keyCode: 'Enter' });
});
