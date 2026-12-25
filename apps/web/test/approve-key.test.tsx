import type { TaskDetail } from '@handline/client';
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

const press = vi.hoisted(() => ({ approve: vi.fn(), approveWith: vi.fn(), sendBack: vi.fn(), keptNote: () => undefined }));
vi.mock('@handline/app-data', async (real) => ({
  ...(await real<object>()),
  keptState: (first: () => object) => () => ({ state: first(), set() {} }),
  useDirectory: () => ({ agents: [], people: [], workspaces: [] }),
  useNameOf: () => (k: string) => k,
  usePendingVerdicts: () => new Map(),
  useUploadImage: () => async () => ({ id: 'x' }),
  useVerdictPress: () => press,
  useSettledVerdict: () => undefined,
}));
vi.mock('#src/connection/lost.ts', () => ({ useLost: () => false }));

const { Verdict } = await import('#src/tools/Verdict.tsx');
const { PaneFocused } = await import('#src/layout/openTab.tsx');

const task = { id: 7, title: 'A badge', to: 'ui', state: 'doing', review: { ready: true, comment: 1 } } as unknown as TaskDetail;
const heard = vi.fn();

function Page() {
  return (
    <PaneFocused.Provider value>
      <Verdict t={task} bare oneLine />
      <textarea onKeyDown={heard} />
    </PaneFocused.Provider>
  );
}

let root: Root;
let el: HTMLDivElement;
const show = () => act(() => root.render(<Page />));
/** Ctrl+Enter is the same key where the tests run, off a Mac. */
const commandEnter = (on: Element, more: KeyboardEventInit = {}) =>
  act(() => void on.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true, bubbles: true, cancelable: true, ...more })));

beforeEach(() => {
  vi.clearAllMocks();
  el = document.createElement('div');
  document.body.append(el);
  root = createRoot(el);
});
afterEach(() => {
  act(() => root.unmount());
  el.remove();
});

it('Cmd+Enter in the box is the box’s, and never approves; outside it, it approves', () => {
  show();
  commandEnter(el.querySelector('textarea')!);
  expect(heard).toHaveBeenCalledTimes(1);
  expect(press.approve).not.toHaveBeenCalled();
  commandEnter(el);
  expect(press.approve).toHaveBeenCalledTimes(1);
});

it('a held key approves nothing', () => {
  show();
  commandEnter(el, { repeat: true });
  expect(press.approve).not.toHaveBeenCalled();
});

it('Approve goes at once; the chevron opens the note mode instead', () => {
  show();
  act(() => [...el.querySelectorAll('button')].find((b) => b.textContent?.includes('Approve'))!.click());
  expect(press.approve).toHaveBeenCalledTimes(1);
  act(() => el.querySelector<HTMLButtonElement>('[aria-label="Approve with a note"]')!.click());
  expect(press.approve).toHaveBeenCalledTimes(1);
});
