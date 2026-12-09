// The agent verbs of the bridge's AGENT_KEYS (tui.py): each one's words and the call it makes.

export type VerbId = 'interrupt' | 'close' | 'restart' | 'restart_fresh' | 'park' | 'move' | 'clear_stall' | 'force_start';

export interface Verb {
  id: VerbId;
  label: string;
  /** The daemon method behind it; a verb whose method the daemon does not list shows disabled. */
  method: 'session.interrupt' | 'session.stop' | 'session.restart' | 'session.park' | 'agent.move' | 'agent.unstall' | 'agent.force_start';
  /** Shown while the write is in flight, in the state cell. */
  gerund: string;
  /** One sentence of consequence for the confirmation; absent when the verb asks nothing. */
  ask?: string;
}

const V = ({
  id,
  label,
  method,
  gerund,
  ask,
}: {
  id: VerbId;
  label: string;
  method: Verb['method'];
  gerund: string;
  ask?: string;
}): [VerbId, Verb] => [id, { id, label, method, gerund, ask }];

export const VERBS: Record<VerbId, Verb> = Object.fromEntries([
  V({ id: 'interrupt', label: 'Interrupt', method: 'session.interrupt', gerund: 'interrupting…' }),
  V({
    id: 'close',
    label: 'Close',
    method: 'session.stop',
    gerund: 'closing…',
    ask: 'Terminal, worktree and account stay',
  }),
  V({
    id: 'restart',
    label: 'Restart',
    method: 'session.restart',
    gerund: 'restarting…',
    ask: 'Same conversation, new session',
  }),
  V({
    id: 'restart_fresh',
    label: 'Restart fresh',
    method: 'session.restart',
    gerund: 'restarting…',
    ask: 'New session · context dropped',
  }),
  V({ id: 'park', label: 'Park', method: 'session.park', gerund: 'parking…', ask: 'Wakes on the next task' }),
  V({ id: 'move', label: 'Move account', method: 'agent.move', gerund: 'moving…' }),
  V({
    id: 'force_start',
    label: 'Start now',
    method: 'agent.force_start',
    gerund: 'starting…',
    ask: 'Once, though paused',
  }),
  V({
    id: 'clear_stall',
    label: 'Wake it',
    method: 'agent.unstall',
    gerund: 'waking…',
    ask: 'Clears the stall',
  }),
] as [VerbId, Verb][]) as Record<VerbId, Verb>;

/** The call a verb makes. */
export function callOf(v: Verb, agent: string, account?: string): { method: Verb['method']; params: Record<string, unknown> } {
  const params: Record<string, unknown> = { agent };
  if (v.id === 'close') params.mode = 'close';
  if (v.id === 'restart_fresh') params.fresh = true;
  if (v.id === 'move') params.account = account;
  return { method: v.method, params };
}
