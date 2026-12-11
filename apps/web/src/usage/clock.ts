// The times Usage shows, on the 24-hour clock whatever the locale.
import { APP_LOCALE } from '@handline/app-core/shared';

const CLOCK = { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' } as const;

/** "17:40". */
export const clockOf = (iso: string) => new Date(iso).toLocaleTimeString(APP_LOCALE, CLOCK);

/** "Fri 09:00". */
export const dayClock = (iso: string) => new Date(iso).toLocaleString(APP_LOCALE, { weekday: 'short', ...CLOCK });
