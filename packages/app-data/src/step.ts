// One step of an agent's transcript whole (chat.step): a page carries only what its folded row shows, and opening it reads the rest.
import { useQuery } from '@tanstack/react-query';
import { useStore } from '@handline/app-react';
import type { TranscriptItem } from '@handline/client';
import { useOrLost } from '#src/lost.ts';
import { useData, useServes } from '#src/data-context.ts';
import { keyOf } from '#src/reads.ts';

/** The step whole while `open`, cached by its id; read again, showing the last answer meanwhile, once its item says it stopped or got output. */
export function useStep(agent: string, item: Pick<TranscriptItem, 'id' | 'running' | 'lines' | 'added' | 'removed'>, open: boolean) {
  const store = useStore();
  const { daemon } = useData();
  const { served, open: connected } = useServes('chat.step');
  const running = !!item.running;
  const q = useQuery({
    queryKey: [...keyOf(daemon, 'chat.step', { item: item.id }), agent, running, item.lines, item.added, item.removed],
    queryFn: () => store.client.call('chat.step', { agent, item: item.id }),
    enabled: open && served && connected,
    staleTime: Infinity,
    placeholderData: (prev) => prev,
  });
  return useOrLost(q, { wanted: open && served });
}
