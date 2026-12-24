import { useAgents } from '@handline/app-data';
import type { AgentScreen } from '@handline/client';

/** What the app says of an agent's browser: its row, null while the agent has none. */
export function useBrowser(agent: string): AgentScreen | null {
  return (
    useAgents()
      .data?.agents.find((a) => a.key === agent)
      ?.screens?.find((s) => s.source === 'browser') ?? null
  );
}

/** What the row and the full screen call the agent's last act ("clicking Sign up"): unknown acts read as using it. */
const ACT: Record<string, string> = {
  button: 'pressing',
  click: 'clicking',
  download: 'downloading',
  drag: 'dragging',
  hover: 'hovering',
  open: 'opening',
  press: 'pressing',
  scroll: 'scrolling',
  select: 'selecting',
  tap: 'tapping',
  type: 'typing',
  upload: 'uploading',
};
export const actWord = (act: string | undefined) => (act && ACT[act]) || 'using it';
