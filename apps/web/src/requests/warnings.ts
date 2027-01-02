/* eslint-disable handline/copy -- the agreed words, which the design writes as sentences */
// A daemon warning's icon and word in Requests.
import type { PendingRequest } from '@handline/client';
import { Bell, HardDrive, KeyRound, MailWarning, Snail } from 'lucide-react';

export const WARN: Record<NonNullable<PendingRequest['warning']>['kind'], typeof HardDrive> = {
  disk: HardDrive,
  slow: Snail,
  login: KeyRound,
  github: KeyRound,
  signin: KeyRound,
  delivery: MailWarning,
  undelivered: MailWarning,
  notice: Bell,
};

/** In Requests, beside the icon of a warning: what it is about. */
export const WARN_WORD: Record<NonNullable<PendingRequest['warning']>['kind'], string> = {
  disk: 'Disk',
  slow: 'Slow',
  login: 'Account',
  github: 'GitHub',
  signin: 'Handline',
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

type Slow = NonNullable<NonNullable<PendingRequest['warning']>['slow']>;

const named = (names: readonly string[]) => (names.length < 2 ? names.join('') : `${names.slice(0, -1).join(', ')} and ${names.at(-1)}`);

/** Why Handline is slow, under an alert: one cause, the database's lock before a busy device, and at most two programs. */
export function slowNote({ causes, programs }: Slow): string {
  if (causes.includes('locked')) return 'Its database was locked';
  if (causes.includes('handline')) return 'The cause is Handline itself';
  return programs.length ? `Busy with ${named(programs.slice(0, 2))}` : 'Busy';
}

/** The same on the device's page, with every cause that holds. */
export function slowCause({ causes, programs, device }: Slow): string {
  if (causes.includes('handline')) return `The cause is Handline itself, not ${device}`;
  const busy = programs.length ? `${device} is busy with ${named(programs)}` : `${device} is busy`;
  if (!causes.includes('locked')) return busy;
  return causes.includes('busy') ? `Its database was locked, and ${busy}` : 'Its database was locked';
}
