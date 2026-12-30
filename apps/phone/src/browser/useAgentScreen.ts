import { useAgents } from '@handline/app-data';
import type { AgentScreen } from '@handline/client';

/** The agent screens this app shows: its browser and its iOS Simulator. */
export type Shown = 'browser' | 'sim';

/** What the app says of an agent's screen: its row, null while the agent has none. An Android device is not shown here. */
export function useAgentScreen(agent: string, source: Shown): AgentScreen | null {
  return (
    useAgents()
      .data?.agents.find((a) => a.key === agent)
      ?.screens?.find((s) => s.source === source && s.platform !== 'android') ?? null
  );
}

/** What the row and the full screen call it: a simulator by its device's name, when that is known. */
export const nameOf = (source: Shown, screen: AgentScreen | null) => (source === 'sim' ? screen?.device || 'Simulator' : 'Browser');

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
