// What a press already settled elsewhere ended as, in its buttons' place: the same line as one answered here, with "on <device>" added.
import type { Settled } from '@handline/app-data';
import { Check, Minus, X } from 'lucide-react';
import { Ended } from '#src/ui/Ended.tsx';

const WORD: Record<string, string> = {
  approved: 'Approved',
  allowed: 'Allowed',
  answered: 'Answered',
  rejected: 'Denied',
  denied: 'Denied',
  refused: 'Refused',
  removed: 'Removed',
  withdrawn: 'Withdrawn',
  ended: 'Ended',
  expired: 'Expired',
};
const WENT = ['approved', 'allowed', 'answered'];
const NO = ['rejected', 'denied', 'refused'];

/** `words` rename an outcome for what was asked ("approved" is "Saved" for a secret). */
export function SettledEnded({ settled, words = {} }: { settled: Settled; words?: Record<string, string> }) {
  const word = words[settled.outcome] ?? WORD[settled.outcome];
  const said = word ? `${word}${settled.device ? ` on ${settled.device}` : ''}` : settled.reason;
  const icon = WENT.includes(settled.outcome) ? Check : NO.includes(settled.outcome) ? X : Minus;
  return <Ended icon={icon} said={said} at={settled.at} />;
}
