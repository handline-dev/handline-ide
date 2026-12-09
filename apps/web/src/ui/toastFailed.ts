import { classify, sentence } from '@handline/app-data';
import { useEffect } from 'react';
import { toast } from '#src/ui/toast.tsx';

/** A failed action as one warning line: a daemon's reason is written for people and kept; a dropped connection or a code error is not. */
export function failedLine(what: string, e: unknown): string {
  if (typeof e === 'string') return `${what}: ${e || 'no answer from Handline'}`; // useKeyed's refusal, already a sentence
  const f = classify(e);
  const told = f.kind === 'refused' || f.kind === 'busy' || f.kind === 'not_served' || f.kind === 'not_found';
  return `${what}: ${told ? sentence(f) : 'no answer from Handline'}`;
}

export const toastFailed = (what: string, e: unknown, o: { ms?: number } = {}) => toast(failedLine(what, e), { tone: 'warning', ...o });

/** A refusal that holds while its cause does (a draft's problem): a toast that stays until the text changes or clears. */
export function useToastWhile(text: string | null | undefined) {
  useEffect(() => (text ? toast(text, { tone: 'warning', ms: null }) : undefined), [text]);
}
