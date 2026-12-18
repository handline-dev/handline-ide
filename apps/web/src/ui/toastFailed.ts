import { classify, sentence } from '@handline/app-data';
import { toast } from '#src/ui/toast.tsx';

// The account server's codes that reach the shell's reasons as "account server: <code> (<status>)", in plain words.
const SERVER_SAYS: Record<string, string> = {
  invalid_invite: 'Invite used or expired · ask its sender for a new one', // copy-ok: what to do next, as the phone says it
  already_member: 'Already in that cluster',
};

/** A refusal the desktop shell gave with its reason, which is written for people: failedLine keeps it. */
export class Refused extends Error {
  constructor(reason: string) {
    const code = /account server: (?<code>\w+) \(\d+\)/.exec(reason)?.groups?.code;
    super((code && SERVER_SAYS[code]) || reason);
    this.name = 'Refused';
  }
}

/** A failed action as one warning line: a daemon's or the shell's reason is written for people and kept; a dropped connection or a code error is not. */
export function failedLine(what: string, e: unknown): string {
  if (typeof e === 'string') return `${what}: ${e || 'no answer from Handline'}`; // useKeyed's refusal, already a sentence
  if (e instanceof Refused) return `${what}: ${e.message || 'no answer from Handline'}`;
  const f = classify(e);
  const told = f.kind === 'refused' || f.kind === 'busy' || f.kind === 'not_served' || f.kind === 'not_found';
  return `${what}: ${told ? sentence(f) : 'no answer from Handline'}`;
}

export const toastFailed = (what: string, e: unknown, o: { ms?: number } = {}) => toast(failedLine(what, e), { tone: 'warning', ...o });
