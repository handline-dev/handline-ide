// A daemon warning's icon and word in Requests.
import type { PendingRequest } from '@handline/client';
import { Bell, HardDrive, KeyRound, ListChecks, MailWarning } from 'lucide-react';

export const WARN: Record<NonNullable<PendingRequest['warning']>['kind'], typeof HardDrive> = {
  disk: HardDrive,
  login: KeyRound,
  delivery: MailWarning,
  undelivered: MailWarning,
  notice: Bell,
  review: ListChecks,
};

/** In Requests, beside the icon of a warning: what it is about. */
export const WARN_WORD: Record<NonNullable<PendingRequest['warning']>['kind'], string> = {
  disk: 'Disk',
  login: 'Account',
  delivery: 'Delivery',
  undelivered: 'Delivery',
  notice: 'Notice',
  review: 'Review',
};

/** A daemon warning about the machine, not a question to the founder: it shows under the bar's Alerts, not in Requests. */
export const isAlert = (p: PendingRequest) => !!p.warning && p.warning.kind !== 'review';

/** An alert in plain words for the bar's Alerts, from what the warning is about; null where the daemon's own line says it best. */
export function alertWords(w: NonNullable<PendingRequest['warning']>, nameOf: (key: string) => string): string | null {
  const who = w.agent ? nameOf(w.agent) : 'An agent';
  if (w.kind === 'notice' && w.stall) return `${who} could not start`;
  if (w.kind === 'login') return `${w.account ?? 'An account'} is logged out`;
  if (w.kind === 'disk') return 'The disk is almost full';
  if (w.kind === 'delivery') return `Your message did not reach ${who}`;
  if (w.kind === 'undelivered') return `A task could not be given to ${who}`;
  return null;
}
