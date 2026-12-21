import { invalidParams, refused } from '#src/errors.ts';

const DRAFT_TTL_SECONDS = 60 * 60;
const DRAFT_KEY = /^[A-Za-z0-9_-]{16,64}$/;

export function draftOf(key: unknown, person: string, field: 'draft' | 'drafts'): string {
  if (typeof key !== 'string' || !DRAFT_KEY.test(key)) {
    const subject = field === 'draft' ? 'draft is a key of' : 'drafts contains a key that is not';
    throw invalidParams(`${subject} 16 to 64 letters, digits, underscores or hyphens`, field);
  }
  return `${key}:${person}`;
}

/** A discarded draft refuses a late upload from the same person for an hour. */
export class DiscardedDrafts {
  private readonly expiries = new Map<string, number>();
  private readonly now: () => number;

  constructor(now: () => Date) {
    this.now = () => Math.floor(now().getTime() / 1000);
  }

  remember(drafts: unknown, person: string): Set<string> {
    if (!Array.isArray(drafts) || drafts.length < 1 || drafts.length > 20)
      throw invalidParams('drafts is a list of 1 to 20 draft keys', 'drafts');
    const keys = new Set(drafts.map((key: unknown) => draftOf(key, person, 'drafts')));
    const now = this.now();
    for (const [key, expiry] of this.expiries) if (expiry <= now) this.expiries.delete(key);
    for (const key of keys) this.expiries.set(key, now + DRAFT_TTL_SECONDS);
    return keys;
  }

  check(key: string | undefined): void {
    if (key === undefined) return;
    const expiry = this.expiries.get(key);
    if (expiry !== undefined && expiry > this.now()) throw refused({ gate: 'state', reason: 'this draft upload was discarded' });
  }
}
