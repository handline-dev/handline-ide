import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { describe, expect, it, vi } from 'vitest';

// A hook that gives a new object on every render, as a query hook does, with the same content.
vi.mock('@handline/app-data', async (real) => ({
  ...(await real<object>()),
  useRequests: () => ({ loaded: true, failed: false, turn: [], notes: [], later: [], unseen: [] }),
}));
vi.mock('#src/requests/ServiceRow.tsx', () => ({ useServiceDown: () => false }));
vi.mock('@handline/app-react', async (real) => ({
  ...(await real<object>()),
  useStore: () => ({ client: { onEvent: () => () => {} } }),
}));
vi.mock('#src/ui/refs.tsx', () => ({ useRefs: () => (t: string) => t }));

const { RequestsAcross, useAllRequests } = await import('#src/requests/shared.tsx');

describe('requests read across clusters', () => {
  it('settles: once the data stops changing, nothing renders again', async () => {
    let renders = 0;
    function Reader() {
      renders++;
      useAllRequests();
      return null;
    }
    const root = createRoot(document.createElement('div'));
    await act(() =>
      root.render(
        <RequestsAcross>
          <Reader />
        </RequestsAcross>,
      ),
    );
    await act(() => new Promise((r) => setTimeout(r, 50)));
    const settled = renders;
    await act(() => new Promise((r) => setTimeout(r, 100)));
    expect(renders).toBe(settled);
    expect(settled).toBeLessThan(10);
    act(() => root.unmount());
  });
});
