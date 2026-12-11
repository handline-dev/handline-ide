import { test } from 'node:test';
import assert from 'node:assert/strict';
import { devtoolsEvent, devtoolsInput, InputMarks } from '#src/devtools-input.ts';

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

test('a mark a page never answers ends by itself', async () => {
  const marks = new InputMarks();
  const page = { id: 1, on: () => undefined, removeListener: () => undefined };
  const sent: string[] = [];
  await devtoolsInput(page, async (m) => void sent.push(m), marks).selectAll();
  assert.deepEqual(sent, ['Input.dispatchKeyEvent']);
  assert.equal(marks.has(page), true);
  await new Promise((r) => setTimeout(r, 1100));
  assert.equal(marks.has(page), false);
});
