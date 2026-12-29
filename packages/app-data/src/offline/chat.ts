// The chat while the main computer is away: the app is on this Mac's offline door (client.offline), and an agent's chat is read from the
// Mac's copy of the person's store into the chat's own pages, so useChat shows it. Lines held that are newer than the copy stay alone.
import { useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query';
import { useSelected, useStore } from '@handline/app-react';
import { RpcError } from '@handline/client';
import type { ChatPages } from '#src/chat-events.ts';
import { useData } from '#src/data-context.ts';
import { heldNewer, pageOfCopy, withCopy } from '#src/offline/page.ts';
import { qk } from '#src/reads.ts';

/** The first part of this read's key: not the daemon's, so it is neither kept on the device nor read again with the daemon's reads. */
export const OFFLINE_CHAT = 'offline-chat';

/** `matchedAt`: when the copy last held all the main computer sent it. `newer`: which the chat shows the newest of, the copy or what the
 * app already held (then its age is that of everything else on screen, not the copy's). */
export type OfflineCopy = { status: 'off' | 'loading' | 'none' } | { status: 'copy'; matchedAt: string; newer: 'copy' | 'memory' };

/** The caches holding a chat page laid from a copy. */
const laid = new WeakSet<QueryClient>();

/** The daemon is back: a chat laid from a copy is read again. */
export function dropCopies(qc: QueryClient, daemon: string): void {
  if (laid.delete(qc)) void qc.invalidateQueries({ queryKey: qk.resource(daemon, 'chat.page') });
}

/** Whether the app is on this Mac's offline door: the main computer is away and only a chat can be read, from the Mac's copy. */
export function useOfflineDoor(): boolean {
  return useSelected((s) => s.client.offline === true);
}

/** An agent's chat on the offline door: reads the copy while the app is there. `off` elsewhere; `none` when this Mac may not answer (no
 * copy, or a shared Mac). */
export function useOfflineCopy(agent: string): OfflineCopy {
  const qc = useQueryClient();
  const store = useStore();
  const { daemon } = useData();
  const offline = useOfflineDoor();
  // The store and the cache are those of `daemon`.
  // eslint-disable-next-line @tanstack/query/exhaustive-deps
  const read = useQuery({
    queryKey: [OFFLINE_CHAT, daemon, agent],
    enabled: offline,
    // The door may close and open again between two tries of the daemon: a failed read is asked again.
    refetchInterval: (q) => (q.state.status === 'error' ? 5000 : false),
    queryFn: async (): Promise<OfflineCopy> => {
      try {
        const copy = await store.client.offlineChat(agent);
        const key = qk.chatPage(daemon, agent);
        const held = qc.getQueryData<ChatPages>(key);
        const page = pageOfCopy(copy);
        const newer = held && heldNewer(held, page) ? 'memory' : 'copy';
        qc.setQueryData<ChatPages>(key, held ? withCopy(held, page) : { pages: [page], pageParams: [undefined] });
        laid.add(qc);
        return { status: 'copy', matchedAt: copy.matched_at, newer };
      } catch (e) {
        if (e instanceof RpcError && e.reason === 'store offline') return { status: 'none' };
        throw e;
      }
    },
  });
  return offline ? (read.data ?? { status: 'loading' }) : { status: 'off' };
}
