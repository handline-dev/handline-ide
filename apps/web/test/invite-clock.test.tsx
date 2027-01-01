import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { expect, test, vi } from 'vitest';
import type { Person } from '@handline/client';
import { InviteLine } from '#src/settings/PersonLines.tsx';

test('a renewed invite uses the time of its new link', async () => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date('2026-12-19T00:00:00Z'));
  const node = document.createElement('ul');
  document.body.append(node);
  const root = createRoot(node);
  const person = { key: 'invite', role: 'member', join_state: 'expired' } as Person;
  const writes = { newLink: vi.fn(), remove: vi.fn() } as never;
  await act(() => root.render(<InviteLine p={person} owner w={writes} />));
  vi.setSystemTime(new Date('2026-12-19T00:00:30Z'));
  const renewed = { ...person, join_state: 'invited', invited_until: '2026-12-26T00:00:30Z', invite_link: 'https://example.com' } as Person;
  await act(() => root.render(<InviteLine p={renewed} owner w={writes} />));
  expect(node.textContent).toContain('Expires in 7 days');
  await act(() => root.unmount());
  node.remove();
  vi.useRealTimers();
});
