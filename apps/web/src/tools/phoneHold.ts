// Whether the person's iPhone holds an agent's page in a Web tab here (its screen's holder is a device), read from the agent's screens.
import { useAgents } from '@handline/app-data';

export function useHeldByPhone(agent: string | null | undefined, tab: string): boolean {
  const screens = useAgents().data?.agents.find((a) => a.key === agent)?.screens;
  return screens?.find((s) => s.web_tab === tab)?.holder?.kind === 'device';
}
