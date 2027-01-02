import { act } from 'react';
import { afterEach, expect, it } from 'vitest';
import type { ScreenNotice } from '@handline/client';
import { useScreen } from '#src/index.ts';
import { mount, openStore, probe, stubClient, unmount } from '#test/harness.tsx';

afterEach(unmount);

it("names the agent's last action by what it did, not by the notice's method", async () => {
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
  const p = probe(() => useScreen('team.dev', 'browser'));
  await mount(openStore(stub), p.node);
  const box = { x: 1, y: 2, width: 3, height: 4 };
  await act(async () =>
    watchers.forEach((f) =>
      f({ kind: 'screen_action', agent: 'team.dev', source: 'browser', act: 'type', box, at: '2026-01-01T00:00:00Z' }),
    ),
  );
  expect(p.get().action).toEqual({ kind: 'type', box, n: 1 });
});
