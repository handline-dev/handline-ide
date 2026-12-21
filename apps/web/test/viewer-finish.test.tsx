import { act, type ComponentProps } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { Mark } from '@handline/app-core/shared';
import { ImageViewer } from '#src/viewer/ImageViewer.tsx';

vi.mock('@handline/app-data', async (real) => ({
  ...(await real<object>()),
  useAttachmentUrl: () => ({ url: null }),
  usePreloadOriginal: () => () => {},
}));
vi.mock('#src/viewer/bake.ts', () => ({ bake: async () => new Blob(['x']) }));

let root: Root;
beforeEach(() => {
  const el = document.createElement('div');
  document.body.append(el);
  root = createRoot(el);
});
afterEach(() => {
  act(() => root.unmount());
  document.body.innerHTML = '';
});

async function viewer(over: Partial<ComponentProps<typeof ImageViewer>> = {}) {
  const on = { close: vi.fn(), marked: vi.fn() };
  await act(async () =>
    root.render(
      <ImageViewer pictures={[{ url: 'data:,x', name: 'shot.png' }]} doneLabel="Done" onClose={on.close} onMarked={on.marked} {...over} />,
    ),
  );
  return on;
}
const finish = (repeat = false) =>
  act(async () => void dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', metaKey: true, repeat, cancelable: true })));
const doneButton = () => [...document.querySelectorAll('button')].find((b) => b.textContent === 'Done');
const mark = { id: 1, kind: 'pin', rect: { x: 1, y: 1, w: 8, h: 8 }, text: 'Here' } as Mark;

it('Cmd+Enter with nothing marked leaves the viewer open and hands nothing over', async () => {
  const on = await viewer();
  await finish();
  expect(on.close).not.toHaveBeenCalled();
  expect(on.marked).not.toHaveBeenCalled();
});

it('marks it came with, unchanged, are nothing to hand over; one removed is', async () => {
  const on = await viewer({ seed: [[mark]] });
  expect(doneButton()!.disabled).toBe(true);
  await finish();
  expect(on.marked).not.toHaveBeenCalled();
  await act(async () => document.querySelector<HTMLButtonElement>('[aria-label="Mark 1: Here"]')!.click());
  await act(async () => document.querySelector<HTMLButtonElement>('[aria-label="Remove mark"]')!.click());
  await finish(true);
  expect(on.marked).not.toHaveBeenCalled();
  await finish();
  expect(on.marked).toHaveBeenCalledTimes(1);
  expect(on.close).toHaveBeenCalledTimes(1);
});

it('a picture that comes marked and may go as it is goes with its marks', async () => {
  const on = await viewer({ sendBare: true, seed: [[mark]] });
  await act(async () => void document.querySelector('img')!.dispatchEvent(new Event('load')));
  expect(doneButton()!.disabled).toBe(false);
  await finish();
  expect(on.marked.mock.calls[0][0][0].marks).toEqual([mark]);
});

it('a picture sent as it is waits until it has loaded, and goes once', async () => {
  const on = await viewer({ sendBare: true });
  expect(doneButton()!.disabled).toBe(true);
  await finish();
  expect(on.marked).not.toHaveBeenCalled();
  await act(async () => void document.querySelector('img')!.dispatchEvent(new Event('load')));
  expect(doneButton()!.disabled).toBe(false);
  await act(async () => {
    for (let n = 0; n < 2; n++) dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', metaKey: true, cancelable: true }));
  });
  expect(on.marked).toHaveBeenCalledTimes(1);
});
