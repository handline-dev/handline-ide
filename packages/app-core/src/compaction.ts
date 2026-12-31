// What a chat's line says where the agent's conversation was summarized, or restarted into the same one.

/** Why a conversation began or restarted, as the line says it; a word the daemon adds later shows as it is. */
// @sort-keys
const causes: Record<string, string> = {
  cache_expired: 'cache expired',
  compact_asked: '', // the person's own press gives no reason
  context_full: 'context was full',
  crash_recovery: 'recovered from a crash',
  handoff: 'context was getting full',
  launch: 'launched',
  move: 'moved to another account',
  restart: 'restarted',
  settings_applied: 'settings changed',
  start: 'new work arrived',
  task_done: 'previous task finished',
  wake: '', // a wake gives no reason; an expired cache is recorded as cache_expired
};
export const causeWords = (cause?: string) => (cause ? (causes[cause] ?? cause.replaceAll('_', ' ')) : null);

/** The daemon's `changed`, one change each in plain words: split at the commas outside its brackets, the bracket (file names) dropped, said once. */
export function changesOf(changed?: string): string[] {
  const out: string[] = [];
  let depth = 0;
  let cur = '';
  for (const ch of changed ?? '') {
    if (ch === ',' && depth === 0) {
      out.push(cur.trim());
      cur = '';
      continue;
    }
    if (ch === '(') depth++;
    if (ch === ')') depth = Math.max(0, depth - 1);
    cur += ch;
  }
  out.push(cur.trim());
  return [...new Set(out.map((c) => c.replace(/\s*\(.*$/, '')).filter(Boolean))];
}

/** The line's words: a new conversation says it was summarized, and why; a restart into the same one says what changed in short (one change
 * or several as settings), else why (its own cause `restart` adds nothing). The full changes are behind a click. */
export function compactionLabel(s: { cause?: string; resumed?: boolean; changed?: string }): string {
  const why = causeWords(s.cause);
  if (!s.resumed) return `Conversation summarized${why ? `: ${why}` : ''}`;
  const changes = changesOf(s.changed);
  const what = changes.length > 1 ? 'settings changed' : (changes[0] ?? (s.cause === 'restart' ? null : why));
  return `Restarted${what ? `: ${what}` : ''}`;
}
