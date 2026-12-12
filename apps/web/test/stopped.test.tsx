import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, expect, it, vi } from 'vitest';
import type { ShellDaemon } from '@handline/app-core/shared';
import { Stopped } from '#src/connection/Stopped.tsx';

const render = async (node: React.ReactNode) => {
  const el = document.createElement('div');
  document.body.append(el);
  await act(async () => createRoot(el).render(node));
  return el;
};
const daemon = (state: string) => ({ state, canStart: true, reason: '' }) as unknown as ShellDaemon;
afterEach(() => {
  document.body.innerHTML = '';
  delete (window as { handline?: unknown }).handline;
});

it('a stopped service with nothing kept offers Start, which starts it', async () => {
  const startDaemon = vi.fn(async () => ({ ok: true }));
  (window as { handline?: unknown }).handline = { api: 1, startDaemon };
  await render(<Stopped text="Starting Handline…" daemon={daemon('stopped')} waiting />);
  const start = [...document.querySelectorAll('button')].find((b) => b.textContent === 'Start');
  expect(start).toBeTruthy();
  await act(async () => start!.click());
  expect(startDaemon).toHaveBeenCalledOnce();
});

it('a service starting still shows the spinner', async () => {
  const el = await render(<Stopped text="Starting Handline…" daemon={daemon('starting')} waiting />);
  expect(el.querySelector('[role="status"]')?.textContent).toBe('Starting Handline…');
  expect(document.querySelector('button')).toBeNull();
});
