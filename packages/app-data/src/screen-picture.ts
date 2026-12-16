// A screen capture's picture (screen.picture): bytes read once when it is opened, not kept as a cache entry.
import { useCallback } from 'react';
import { useStore } from '@handline/app-react';
import { unbase64 } from '#src/attachments.ts';
import type { FileData } from '#src/port.ts';

/** Reads one capture's picture. */
export function useReadScreenPicture(): (id: number) => Promise<FileData> {
  const store = useStore();
  return useCallback(
    async (id: number) => {
      const got = await store.client.call('screen.picture', { id });
      return { mime: got.mime, parts: [unbase64(got.data)] };
    },
    [store],
  );
}
