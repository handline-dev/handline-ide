import { act } from 'react';
import { afterEach, describe, expect, it } from 'vitest';
import { setup } from '@handline/fake-daemon/helpers';
import { Store } from '@handline/app-core/shared';
import { useImageDrafts } from '#src/index.ts';
import { mount, probe, unmount } from '#test/harness.tsx';

afterEach(unmount);

describe('a refused attach', () => {
  it('is told once, by the add that caused it, and never again by a later mount for the same agent', async () => {
    const s = setup();
    const store = new Store(s.client);
    await store.start();
    const told: string[] = [];
    const first = probe(() => useImageDrafts({ agent: 'a', onRefused: (why) => told.push(why) }));
    await mount(store, first.node);
    const text = { blob: new Blob(['x']), name: 'notes.txt', mime: 'text/plain', preview: '' };
    await act(async () => void first.get().add([text]));
    expect(told).toEqual(['notes.txt: not PNG, JPEG, GIF, WebP']);
    await unmount();
    const again = probe(() => useImageDrafts({ agent: 'a', onRefused: (why) => told.push(why) }));
    await mount(store, again.node);
    expect(told).toHaveLength(1);
    expect(again.get().drafts).toEqual([]);
  });
});
