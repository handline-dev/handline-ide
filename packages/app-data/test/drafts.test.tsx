import { act } from 'react';
import { afterEach, expect, it } from 'vitest';
import { setup } from '@handline/fake-daemon/helpers';
import { Store } from '@handline/app-core/shared';
import { useDraft } from '#src/index.ts';
import { mount, probe, unmount } from '#test/harness.tsx';

afterEach(unmount);

it('shows what a composer that is gone writes late, on top of what was typed since', async () => {
  const s = setup();
  const store = new Store(s.client);
  await store.start();
  const first = probe(() => useDraft('late'));
  await mount(store, first.node);
  const late = first.get()[1];
  await unmount();
  const next = probe(() => useDraft('late'));
  await mount(store, next.node);
  await act(async () => next.get()[1]('Then '));
  await act(async () => late((now) => `${now}open it`));
  expect(next.get()[0]).toBe('Then open it');
});
