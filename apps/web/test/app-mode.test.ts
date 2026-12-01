import { beforeEach, describe, expect, it, vi } from 'vitest';

const fresh = async () => {
  vi.resetModules();
  return import('#src/layout/appMode.ts');
};

describe('app mode', () => {
  beforeEach(() => localStorage.clear());

  it('opens in the IDE the first time, and in the mode it was left in after', async () => {
    const first = await fresh();
    expect(first.inTown()).toBe(false);
    first.setAppMode('town');
    expect(first.inTown()).toBe(true);
    expect((await fresh()).inTown()).toBe(true);
  });

  it('reads a kept value it does not know as the IDE', async () => {
    localStorage.setItem('web:mode', JSON.stringify('garden'));
    expect((await fresh()).appMode()).toBe('ide');
  });
});
