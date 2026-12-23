import { invalidParams } from '#src/errors.ts';

/** A tag list as the daemon takes it: lowercased, each `[a-z0-9][a-z0-9._-]{0,31}`; the field named when one is not. */
export function tagsOf(given: unknown, field: string): string[] {
  if (given === undefined) return [];
  const ok = Array.isArray(given) && given.every((t) => typeof t === 'string' && /^[a-z0-9][a-z0-9._-]{0,31}$/.test(t.toLowerCase()));
  if (!ok) throw invalidParams(`${field} is a list of tags: lowercase letters, digits, '.', '_' or '-', up to 32`, field);
  return [...new Set((given as string[]).map((t) => t.toLowerCase()))].sort();
}
