import { act } from 'react';
import { afterEach, expect, it } from 'vitest';
import { setup } from '@handline/fake-daemon/helpers';
import { Store } from '@handline/app-core/shared';
import { DataScope, makeQueryClient, useDraft } from '#src/index.ts';
import { readDrafts } from '#src/drafts.ts';
import { port } from '#src/port.ts';
import { mount, probe, unmount } from '#test/harness.tsx';

afterEach(unmount);

it.each([
  [/^(.+):(proposal:\d+)$/, 'test-cluster:proposal:1', ['test-cluster', 'proposal:1']],
  [/^([a-f0-9]{16})\/(.+)$/, '0123456789abcdef/task:1', ['0123456789abcdef', 'task:1']],
] as const)('reads old scoped drafts matching %s until drafts have been stored in the new namespace', (pattern, key, clusterAndBox) => {
  const storage = port();
  storage.legacyDraftKey = pattern;
  try {
    storage.kept.write('drafts', { [key]: 'Scoped draft', 'task:1': 'Unknown cluster', agent: 'Unknown cluster' });
    expect(readDrafts()).toEqual({ [JSON.stringify(clusterAndBox)]: 'Scoped draft' });
    storage.kept.write('cluster-drafts', {});
    expect(readDrafts()).toEqual({});
  } finally {
    delete storage.legacyDraftKey;
  }
});

it.each(['task:1', 'agent', 'proposal:1'])('keeps drafts for %s in their own cluster', async (box) => {
  const store = new Store(setup().client);
  const first = probe(() => useDraft(box));
  const second = probe(() => useDraft(box));
  await mount(
    store,
    <>
      {first.node}
      <DataScope daemonId="another-cluster" client={makeQueryClient()}>
        {second.node}
      </DataScope>
    </>,
  );
  const setFirst = first.get()[1];
  await act(async () => setFirst('First draft'));
  expect(second.get()[0]).toBe('');
  await act(async () => second.get()[1]('Second draft'));
  await act(async () => setFirst((draft) => `${draft} restored`));
  expect(first.get()[0]).toBe('First draft restored');
  expect(second.get()[0]).toBe('Second draft');
});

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
