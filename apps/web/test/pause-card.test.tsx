import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { expect, it, vi } from 'vitest';

const ok = (data: unknown) => ({ isSuccess: true, data });
const status = { state: 'waiting', reason: 'paused', text: 'paused', tasks: [7], until: null, since: null };
const out: Record<string, unknown[]> = {};
vi.mock('@handline/app-data', () => ({
  useAgents: () => ok({ agents: [{ key: 'a', status }] }),
  useTask: () => ok({ title: 'Do it' }),
  useRead: () => ok({}),
  usePending: (m: string) => out[m] ?? [],
  useWrite: () => ({ mutateAsync: vi.fn() }),
}));
vi.mock('#src/connection/lost.ts', () => ({ useLost: () => false }));
vi.mock('#src/ui/toast.tsx', () => ({ toast: vi.fn() }));
import { PauseCard } from '#src/chat/PauseCard.tsx';

it('a press made anywhere shows on the card while its write is out', async () => {
  out['task.send_now'] = [{ task: 7 }];
  const el = document.createElement('div');
  await act(async () => createRoot(el).render(<PauseCard agent="a" />));
  const button = (words: string) => [...el.querySelectorAll('button')].find((b) => b.textContent.includes(words))!;
  expect(button('Run just this').getAttribute('aria-busy')).toBe('true');
  expect(button('Resume all').getAttribute('aria-busy')).toBeNull();
});
