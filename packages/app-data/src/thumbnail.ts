// An attached picture for an app with no Blob URLs: attachments.ts keeps object URLs, which React Native does not have.
import { useQuery } from '@tanstack/react-query';
import { useStore } from '@handline/app-react';
import { useData } from '#src/data-context.ts';

/** The attachment's small copy as a data URI. */
export function useThumbnailUri(id: string) {
  const store = useStore();
  const { daemon } = useData();
  return useQuery({
    queryKey: ['attachment.get', daemon, id],
    queryFn: async () => {
      const { mime, data } = await store.client.call('attachment.get', { id, thumb: true });
      return `data:${mime};base64,${data}`;
    },
    staleTime: Infinity,
  });
}
