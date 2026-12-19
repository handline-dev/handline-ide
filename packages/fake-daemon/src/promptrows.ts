// The rows of requests.view that are an agent's open prompt, one each, worded and dated as the daemon has them (go/internal/reads).
import type { Prompt } from '@handline/contract';
import type { Session } from '#src/session.ts';
import type { Pending } from '#src/taskcomments.ts';

/** A prompt's one line: its command, tool or reason, the first it has. */
export const promptTitle = (p: Prompt): string => p.command || p.tool || p.reason || 'needs your answer';

/** The sessions' own prompts and those a seed put in the inbox, one row per prompt id: a session's prompt its inbox item also carries is one ask. */
export function promptRows(sessions: Iterable<Pick<Session, 'prompt'>>, inbox: Prompt[]): Pending[] {
  const open = new Map<string, Prompt>();
  for (const prompt of [...[...sessions].flatMap((s) => s.prompt ?? []), ...inbox]) if (!open.has(prompt.id)) open.set(prompt.id, prompt);
  return [...open.values()].map((prompt) => ({
    task: null,
    title: promptTitle(prompt),
    kind: prompt.kind === 'permission' ? 'allow' : 'decide',
    source: 'prompt',
    id: prompt.id,
    agent: prompt.agent,
    ask: null,
    warning: null,
    items: [],
    unread: 0,
    first_unread: null,
    last_at: prompt.since,
    prompt,
  }));
}
