import { act } from 'react';
import { afterEach, describe, expect, it } from 'vitest';
import { setup } from '@handline/fake-daemon/helpers';
import { Store } from '@handline/app-core/shared';
import { useImageDrafts } from '#src/index.ts';
import { mount, probe, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

/** Over one chunk, so every upload is open at once. */
const PNG = new Uint8Array(600 * 1024);
PNG.set([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);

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

describe('attaching many at once', () => {
  it('uploads twenty together and says why the next is not taken', async () => {
    const s = setup();
    const store = new Store(s.client);
    await store.start();
    const told: string[] = [];
    const box = probe(() => useImageDrafts({ agent: 'b', onRefused: (why) => told.push(why) }));
    await mount(store, box.node);
    const shot = { blob: new Blob([PNG]), name: 'shot.png', mime: 'image/png', preview: '' };
    await act(async () => void box.get().add(Array.from({ length: 21 }, () => shot)));
    await until(() => !box.get().busy, 'every upload');
    expect(box.get().ids).toHaveLength(20);
    expect(told).toEqual(['20 images at most']);
  });
});

describe('taking the files out for an answer that can be undone', () => {
  it('empties the box, and puts them back uploaded and before those added since', async () => {
    const s = setup();
    const store = new Store(s.client);
    await store.start();
    const box = probe(() => useImageDrafts({ agent: 'c' }));
    await mount(store, box.node);
    const shot = (name: string) => ({ blob: new Blob([PNG]), name, mime: 'image/png', preview: '' });
    await act(async () => void box.get().add([shot('one.png')]));
    await until(() => !box.get().busy, 'the upload');
    const [id] = box.get().ids;
    let out!: ReturnType<ReturnType<typeof useImageDrafts>['takeOut']>;
    await act(async () => void (out = box.get().takeOut()));
    expect(box.get().drafts).toEqual([]);
    await act(async () => void box.get().add([shot('two.png')]));
    await act(async () => out.back());
    await until(() => !box.get().busy, 'the second upload');
    expect(box.get().drafts.map((d) => d.name)).toEqual(['one.png', 'two.png']);
    expect(box.get().ids[0]).toBe(id);
  });
});
