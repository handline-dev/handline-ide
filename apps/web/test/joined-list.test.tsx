import type { ShellCluster } from '@handline/app-core/shared';
import type * as AppData from '@handline/app-data';
import { act, useEffect } from 'react';
import { createRoot } from 'react-dom/client';
import { expect, it, vi } from 'vitest';

// The shell's cluster list, pushed as it is at each state change of this Mac's daemon: a new object every time.
const list = vi.hoisted(() => {
  const heard = new Set<() => void>();
  const l = {
    now: null as ShellCluster[] | null,
    heard,
    push: (v: ShellCluster[]) => {
      l.now = v;
      for (const h of heard) h();
    },
  };
  Object.assign(window, { handline: { api: 1, onClusters: () => () => undefined } });
  return l;
});
vi.mock('#src/shell-values.ts', async () => {
  const { useSyncExternalStore } = await import('react');
  return {
    useShellClusters: () =>
      useSyncExternalStore(
        (f) => {
          list.heard.add(f);
          return () => void list.heard.delete(f);
        },
        () => list.now,
      ),
  };
});
vi.mock('@handline/app-react', async (real) => ({
  ...(await real<object>()),
  useStore: () => ({}),
  useSelected: () => null,
  DaemonProvider: () => null,
}));
vi.mock('@handline/app-data', async (real) => ({
  ...(await real<typeof AppData>()),
  useQueries: () => ({}),
  useData: () => ({ daemon: 'ws://here/rpc' }),
}));

const { JoinedClusters } = await import('#src/connection/clusters.tsx');

it('keeps the app mounted through a second cluster list, equal and then different', async () => {
  let mounts = 0;
  function App() {
    useEffect(() => void mounts++, []);
    return null;
  }
  const own = (relay?: string): ShellCluster[] => [
    { id: '', name: 'Home', daemon: 'ws://here/rpc', token: '', reachable: true, master: true, relay },
  ];
  const root = createRoot(document.createElement('div'));
  await act(() =>
    root.render(
      <JoinedClusters>
        <App />
      </JoinedClusters>,
    ),
  );
  expect(mounts).toBe(0);
  await act(() => list.push(own()));
  expect(mounts).toBe(1);
  await act(() => list.push(own()));
  await act(() => list.push(own('ws://127.0.0.1:9/rpc')));
  expect(mounts).toBe(1);
  act(() => root.unmount());
});
