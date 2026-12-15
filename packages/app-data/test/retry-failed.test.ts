import { describe, expect, it } from 'vitest';
import { focusManager, QueryObserver } from '@tanstack/react-query';
import { makeQueryClient } from '#src/provider.ts';

const settle = () => new Promise((r) => setTimeout(r, 0));

describe('a read on screen when the window is focused again', () => {
  it('runs again when it failed, and a healthy one does not', async () => {
    const qc = makeQueryClient();
    qc.mount();
    let failing = 0;
    let healthy = 0;
    const bad = new QueryObserver(qc, {
      queryKey: ['bad'],
      retry: false,
      queryFn: () => {
        failing += 1;
        throw new Error('no');
      },
    });
    const good = new QueryObserver(qc, { queryKey: ['good'], queryFn: () => (healthy += 1) });
    const offs = [bad.subscribe(() => {}), good.subscribe(() => {})];
    await settle();
    expect([failing, healthy]).toEqual([1, 1]);
    focusManager.setFocused(false);
    focusManager.setFocused(true);
    await settle();
    expect([failing, healthy]).toEqual([2, 1]);
    for (const off of offs) off();
    focusManager.setFocused(undefined);
    qc.unmount();
  });
});
