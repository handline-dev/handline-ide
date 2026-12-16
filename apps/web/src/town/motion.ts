// What a working person's screen shows (monitors.tsx), from what the agents list already says: the tool of its newest call (the first
// word of AgentView.doing's text) while it works, and its state otherwise: reading, writing, running something, or waiting for the
// founder.
import type { Activity } from '@handline/app-core/shared';

/** At work, or its session starting: it will be in a moment, so an office shows it at its desk working already. */
export const atWork = (activity: Activity) => activity === 'working' || activity === 'waking';

export type Motion = 'reading' | 'writing' | 'running' | 'waiting';

/** Tools that look at things without changing them. */
const READS = new Set(['Read', 'Grep', 'Glob', 'LS', 'WebFetch', 'WebSearch', 'NotebookRead', 'ToolSearch']);
/** Tools that change files. */
const WRITES = new Set(['Edit', 'Write', 'MultiEdit', 'NotebookEdit']);

/** The motion of one doing `activity`, its newest call's line `doing` (null when no turn runs or it has called no tool yet); null sits
 *  still. A turn with no call yet is thinking, read as reading; background work at the prompt, or any other tool (a command, a
 *  subagent), is running. */
export function motionOf(activity: Activity, doing: string | null | undefined, { background = false } = {}): Motion | null {
  if (activity === 'you') return 'waiting';
  if (!atWork(activity)) return null;
  if (!doing && background) return 'running';
  const tool = doing?.trim().split(/\s/, 1)[0] ?? '';
  // An MCP tool's name says which server: mcp__<server>__<tool>; its own name is what it does.
  const name = tool.startsWith('mcp__') ? tool.slice(tool.lastIndexOf('__') + 2) : tool;
  if (!name || READS.has(name) || /^(read|get|list|search|find|query|fetch)/i.test(name)) return 'reading';
  if (WRITES.has(name) || /^(write|edit|update|create)/i.test(name)) return 'writing';
  return 'running';
}
