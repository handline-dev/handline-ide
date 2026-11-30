// What a person's view leaves out, as the daemon reads it: the talk between an agent and its own temps.

/** The agent a temp was hired from, "" for anyone else. */
export function hiredFrom(sessions: Map<string, unknown>, key: string): string {
  return (sessions.get(key) as { fx?: { view?: { hired_from?: string } } } | undefined)?.fx?.view?.hired_from ?? '';
}

/** Whether a and b are an agent and one of its own temps, either way. */
export function between(sessions: Map<string, unknown>, a: string, b: string): boolean {
  return !!a && !!b && (hiredFrom(sessions, a) === b || hiredFrom(sessions, b) === a);
}

/** Whether a comment is such talk: a temp's, or an agent's that names (<@key>) only its own temps. */
export function tempComment(sessions: Map<string, unknown>, author: string, body: string): boolean {
  if (hiredFrom(sessions, author)) return true;
  const named = [...body.matchAll(/<@([a-z][a-z0-9.-]*)>/g)].map((m) => m[1]!); // the fake's keys: a7, human, handline.ui
  return named.length > 0 && named.every((k) => hiredFrom(sessions, k) === author);
}
