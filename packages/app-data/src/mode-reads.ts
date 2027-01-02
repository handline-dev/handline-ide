// What a change of a Mac's mode would move, read once at the press.
import { useStore } from '@handline/app-react';
import type { Methods } from '@handline/client';

export function useModeReads() {
  const { client } = useStore();
  return {
    preview: (node: string, value: Methods['node.own_tasks_preview']['params']['value']) =>
      client.call('node.own_tasks_preview', { node, value }),
    agents: () => client.call('agents.list', {}),
    places: (agent: string) => client.call('agent.places', { agent }),
  };
}
