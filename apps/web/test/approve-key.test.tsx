import type { TaskDetail } from '@handline/client';
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

const press = vi.hoisted(() => ({ approve: vi.fn(), approveWith: vi.fn(), sendBack: vi.fn(), keptNote: () => undefined }));
const box = vi.hoisted(() => ({ backing: false }));
vi.mock('@handline/app-data', async (real) => ({
  ...(await real<object>()),
  keptState: (first: () => object) => () => ({ state: first(), set() {} }),
  useDirectory: () => ({ agents: [], people: [], workspaces: [] }),
  useNameOf: () => (k: string) => k,
  usePendingVerdicts: () => new Map(),
  useSendBackOpen: () => box.backing,
  useUploadImage: () => async () => ({ id: 'x' }),
  useVerdictPress: () => press,
}));
vi.mock('#src/connection/lost.ts', () => ({ useLost: () => false }));

const { useBoxNote } = await import('#src/tools/boxNote.ts');
const { Verdict } = await import('#src/tools/Verdict.tsx');
const { PaneFocused } = await import('#src/layout/openTab.tsx');

const task = { id: 7, title: 'A badge', to: 'ui', state: 'doing', review: { ready: true, comment: 1 } } as unknown as TaskDetail;
const attach = { ids: [], uploads: [], folders: [], marked: { list: [] }, sendable: true, takeOut: () => ({ back() {}, gone() {} }) };
const heard = vi.fn();

function Page({ draft }: { draft: string }) {
  const { note, hand, taken } = useBoxNote(task, { draft, setDraft() {}, attach: attach as never, reply: null, setReply() {} });
  return (
    <PaneFocused.Provider value>
      <Verdict t={task} bare oneLine boxNote={note} boxTaken={taken} />
      <textarea onKeyDown={heard} />
      <button type="button" data-hand onClick={() => hand.setTo(hand.to ? null : 'client')} />
    </PaneFocused.Provider>
  );
}

let root: Root;
let el: HTMLDivElement;
const show = (draft = '') => act(() => root.render(<Page draft={draft} />));
const hand = () => act(() => el.querySelector<HTMLButtonElement>('[data-hand]')!.click());
/** Ctrl+Enter is the same key where the tests run, off a Mac. */
const commandEnter = (on: Element, more: KeyboardEventInit = {}) =>
  act(() => void on.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true, bubbles: true, cancelable: true, ...more })));

beforeEach(() => {
  vi.clearAllMocks();
  box.backing = false;
  el = document.createElement('div');
  document.body.append(el);
  root = createRoot(el);
});
afterEach(() => {
  act(() => root.unmount());
  el.remove();
});

it('Cmd+Enter never approves while a Send back is open: in the box it is the box’s', () => {
  box.backing = true;
  show('The badge covers the name');
  commandEnter(el.querySelector('textarea')!);
  expect(heard).toHaveBeenCalledTimes(1);
  commandEnter(el);
  expect(press.approve).not.toHaveBeenCalled();
  expect(press.approveWith).not.toHaveBeenCalled();
  box.backing = false;
  show();
  commandEnter(el.querySelector('textarea')!);
  expect(press.approve).toHaveBeenCalledTimes(1);
});

it('nor while the comment hands the task to someone; dropped, it is Approve’s again', () => {
  show('Yours');
  hand();
  commandEnter(el.querySelector('textarea')!);
  expect(heard).toHaveBeenCalledTimes(1);
  commandEnter(el);
  expect(press.approveWith).not.toHaveBeenCalled();
  hand();
  commandEnter(el);
  expect(press.approveWith).toHaveBeenCalledTimes(1);
});

it('a held key approves nothing, and does not reach the box', () => {
  show('Looks good');
  commandEnter(el.querySelector('textarea')!, { repeat: true });
  expect(press.approveWith).not.toHaveBeenCalled();
  expect(heard).not.toHaveBeenCalled();
});
