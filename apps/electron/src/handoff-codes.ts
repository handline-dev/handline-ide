// The one-time sign-in codes a handline://team link brought, kept in this process only: a code is never sent to the page, written to a log,
// put in a URL or an event. A code lives a few minutes (the account server's own limit is shorter), and a new link for a team replaces it.
const LIVES_MS = 10 * 60_000;
const kept = new Map<string, { code: string; at: number }>();

export const keepHandoff = (id: string, code: string, now = Date.now()): void => void kept.set(id, { code, at: now });
export const dropHandoff = (id: string): void => void kept.delete(id);

/** The code held for a team, or null when there is none or it is too old. */
export function peekHandoff(id: string, now = Date.now()): string | null {
  const held = kept.get(id);
  if (held && now - held.at > LIVES_MS) kept.delete(id);
  return kept.get(id)?.code ?? null;
}
