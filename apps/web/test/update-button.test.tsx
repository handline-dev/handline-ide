import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import type { ShellUpdate } from '@handline/app-core/shared';
import { afterEach, expect, test, vi } from 'vitest';
import type { ClusterUpdateStep } from '#src/settings/data/devices.ts';
const cluster = vi.hoisted(() => ({ step: undefined as ClusterUpdateStep | undefined }));
vi.mock('#src/settings/data/devices.ts', () => ({ useClusterUpdateStep: () => cluster.step }));
import { UpdateRow, useShellUpdate, useUpdateShare } from '#src/sidebar/UpdateButton.tsx';

const view = (phase: ShellUpdate['phase'], over: Partial<ShellUpdate> = {}): ShellUpdate => ({
  phase,
  step: '',
  fraction: 0,
  reason: '',
  version: '',
  downloaded: false,
  ...over,
});

let root: Root | null = null;
let box: HTMLDivElement;
function Probe() {
  const u = useShellUpdate();
  const share = useUpdateShare(u);
  return u ? <UpdateRow u={u} share={share} /> : null;
}
const buttons = () => [...box.querySelectorAll('button')];
const press = (label: string) => {
  const b = buttons().find((x) => x.textContent === label);
  expect(b).toBeTruthy();
  act(() => b!.click());
};

function fakeShell() {
  let push: (v: ShellUpdate) => void = () => {};
  const updateAct = vi.fn(() => Promise.resolve({ ok: true as const }));
  (window as { handline?: unknown }).handline = {
    api: 1,
    updateAct,
    onUpdate: (cb: (v: ShellUpdate) => void) => {
      cb(view('idle'));
      push = cb;
      return () => {};
    },
  };
  box = document.body.appendChild(document.createElement('div'));
  root = createRoot(box);
  act(() => root!.render(<Probe />));
  return { updateAct, send: (v: ShellUpdate) => act(() => push(v)) };
}

afterEach(() => {
  act(() => root?.unmount());
  box.remove();
  delete (window as { handline?: unknown }).handline;
});

test('a ready update is a row with Restart now, which restarts; a put-off one still is', async () => {
  const s = fakeShell();
  expect(box.textContent).toBe('');
  for (const phase of ['ready', 'later'] as const) {
    s.send(view(phase));
    expect(box.textContent).toContain('Update ready');
    press('Restart now');
    await act(async () => {}); // the call settles and the button is free again
  }
  expect(s.updateAct.mock.calls).toEqual([['restart'], ['restart']]);
});

test('while it builds the row shows the step; a failure offers Try again; idle has no row', () => {
  const s = fakeShell();
  s.send(view('preparing', { step: 'Building (2 of 3)' }));
  expect(box.textContent).toBe('Building (2 of 3)');
  s.send(view('failed', { reason: 'Disk full' }));
  press('Try again');
  expect(s.updateAct).toHaveBeenCalledWith('retry');
  s.send(view('failed', { version: '0.1.9', reason: 'Move Handline to Applications first', fix: 'move' }));
  expect(box.textContent).toBe('Move Handline to Applications firstMove');
  s.send(view('idle'));
  expect(box.textContent).toBe('');
});

test('a ready update names no version and links its changes; the version shows while it installs', () => {
  const s = fakeShell();
  const page = 'https://github.com/o/r/releases/tag/v0.1.9';
  s.send(view('ready', { version: '0.1.9', page }));
  expect(box.querySelector('h2')?.textContent).toBe('Update ready');
  expect(box.textContent).not.toContain('0.1.9');
  expect(box.querySelector('a')?.getAttribute('href')).toBe(page);
  s.send(view('ready', { version: '0.1.9' }));
  expect(box.querySelector('a')).toBeNull();
  s.send(view('preparing', { version: '0.1.9', page }));
  expect(box.querySelector('h2')?.textContent).toBe('Updating to 0.1.9');
  s.send(view('preparing', { version: '0.1.9', page, chain: 'mac' }));
  expect([...box.querySelectorAll('li')].map((x) => x.textContent)).toEqual(['Main computer', 'This Mac']);
});

test('an update through the master fills by the cluster update, and this Mac alone by its own download', () => {
  const s = fakeShell();
  const mini = { id: 'n-mini', name: 'Mac mini', here: false, share: 0.62, state: 'moving' as const, main: false, afterMain: false };
  const here = { id: 'n-here', name: 'MacBook', here: true, share: 0, state: 'moving' as const, main: false, afterMain: false };
  const lines = () => [...box.querySelectorAll('li')].map((x) => x.textContent);
  cluster.step = { done: 0, total: 2, fraction: 0.31, machines: [mini, here] };
  const at = (over: Partial<ShellUpdate>) => {
    s.send(view('preparing', { version: '0.1.9', ...over }));
    return buttons().at(-1)?.textContent;
  };
  expect(at({ step: 'Updating the main computer', chain: 'master' })).toBe('Updating 0/2 · 31%');
  expect(lines()).toEqual(['Mac mini62%', 'This Mac0%']);
  cluster.step = { done: 1, total: 2, fraction: 0.62, machines: [{ ...mini, share: 1, state: 'arrived' }, here] };
  expect(at({ step: 'Downloading', fraction: 0.24, chain: 'mac' })).toBe('Updating 1/2 · 62%');
  expect(lines()).toEqual(['Mac mini100%', 'This Mac24%']);
  cluster.step = undefined;
  expect(at({ step: 'Downloading', fraction: 0.4 })).toBe('Updating 40%');
});
