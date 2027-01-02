import { act } from 'react';
import { afterEach, expect, it, vi } from 'vitest';
import type { ScreenBox, ScreenNotice } from '@handline/client';
import { useScreen } from '#src/index.ts';
import { mount, openStore, probe, stubClient, unmount } from '#test/harness.tsx';

afterEach(async () => {
  await unmount();
  vi.useRealTimers();
});

const BOX = { x: 1, y: 2, width: 3, height: 4 };

async function watching() {
  const watchers = new Set<(n: ScreenNotice) => void>();
  const stub = Object.assign(
    stubClient(() => ({ frame: null, holder: null })),
    {
      screen: {
        add: (f: (n: ScreenNotice) => void) => {
          watchers.add(f);
          return () => watchers.delete(f);
        },
      },
    },
  );
  const p = probe(() => useScreen('team.dev', 'sim'));
  await mount(openStore(stub), p.node);
  const send = (kind: string, box: ScreenBox | null) =>
    act(async () =>
      watchers.forEach((f) => f({ kind: 'screen_action', agent: 'team.dev', source: 'sim', act: kind, box, at: '2026-01-01T00:00:00Z' })),
    );
  return { get: p.get, send };
}

it('takes an act without a box as the latest one, and keeps the box of the one before', async () => {
  const { get, send } = await watching();
  await send('tap', BOX);
  expect(get().action).toEqual({ kind: 'tap', box: BOX, n: 1 });
  await send('type', null);
  expect(get().act).toEqual({ kind: 'type', n: 2 });
  expect(get().action).toEqual({ kind: 'tap', box: BOX, n: 1, over: true });
});

it('drops the act after 10 s, each act starting them again, and keeps when it came', async () => {
  vi.useFakeTimers();
  const wait = (ms: number) => act(async () => void (await vi.advanceTimersByTimeAsync(ms)));
  const { get, send } = await watching();
  await send('type', null);
  await wait(9000);
  await send('type', null);
  await wait(9000);
  expect(get().act).toEqual({ kind: 'type', n: 2 });
  const at = get().actedAt;
  await wait(1000);
  expect([get().act, get().actedAt]).toEqual([null, at]);
  expect(at).not.toBeNull();
});
