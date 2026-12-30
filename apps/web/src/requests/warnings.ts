// A daemon warning's icon and word in Requests.
import type { PendingRequest } from '@handline/client';
import { Bell, HardDrive, KeyRound, MailWarning, Snail } from 'lucide-react';

export const WARN: Record<NonNullable<PendingRequest['warning']>['kind'], typeof HardDrive> = {
  disk: HardDrive,
  slow: Snail,
  login: KeyRound,
  delivery: MailWarning,
  undelivered: MailWarning,
  notice: Bell,
};

/** In Requests, beside the icon of a warning: what it is about. */
export const WARN_WORD: Record<NonNullable<PendingRequest['warning']>['kind'], string> = {
  disk: 'Disk',
  slow: 'Slow',
  login: 'Account',
  delivery: 'Delivery',
  undelivered: 'Delivery',
  notice: 'Notice',
};

/** An alert in plain words for the bar's Alerts, from what the warning is about; null where the daemon's own line says it best. */
export function alertWords(
  w: NonNullable<PendingRequest['warning']>,
  names: {
    nameOf: (key: string) => string;
    accountLabel: (name: string) => string;
    deviceName: (node: string) => string | undefined;
  },
): string | null {
  const { nameOf, accountLabel, deviceName } = names;
  const who = w.agent ? nameOf(w.agent) : 'An agent';
  if (w.kind === 'login') return `${w.account ? accountLabel(w.account) : 'An account'} is logged out`;
  if (w.kind === 'disk') {
    const device = w.machine ? deviceName(w.machine) : undefined;
    return device ? `${device}: disk low` : null;
  }
  if (w.kind === 'delivery') return `Your message did not reach ${who}`;
  if (w.kind === 'undelivered') return `Task not delivered to ${who}`;
  return null;
}
