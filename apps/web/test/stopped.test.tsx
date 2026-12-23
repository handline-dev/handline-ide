import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, expect, it, vi } from 'vitest';
import type { ShellDaemon } from '@handline/app-core/shared';
import { Stopped } from '#src/connection/Stopped.tsx';
import { ModalHost } from '#src/ui/modal.tsx';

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

it('a removed Mac opens Join over its own modal, which says where each link comes from', async () => {
  await render(
    <>
      <Stopped text="" daemon={daemon('running')} removed cluster="Blue Harbor" />
      <ModalHost />
    </>,
  );
  expect(document.querySelector('[role="dialog"]')?.textContent).toContain('This Mac was removed from Blue Harbor');
  const join = [...document.querySelectorAll('button')].find((b) => b.textContent === 'Join another cluster');
  await act(async () => join!.click());
  const opened = [...document.querySelectorAll('[role="dialog"]')].at(-1)!.textContent;
  expect(opened).toContain('Join with a link');
  expect(opened).toContain('Device link');
  expect(opened).toContain('Invite link');
});

it('a removal that names no cluster says its cluster', async () => {
  await render(<Stopped text="" daemon={daemon('running')} removed cluster="" />);
  expect(document.querySelector('[role="dialog"]')?.textContent).toContain('This Mac was removed from its cluster');
});
