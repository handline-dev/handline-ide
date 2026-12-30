// The one place a time, an age or a length of time becomes text.

/** The app's text is English, so its dates are too, whatever the Mac's language. */
export const APP_LOCALE = 'en-US';

/** One unit, the biggest: "45s", "12m", "3h", "2d". */
export function shortSpan(seconds: number): string {
  const s = Math.max(0, Math.round(seconds));
  return s < 60 ? `${s}s` : s < 3600 ? `${Math.floor(s / 60)}m` : s < 86400 ? `${Math.floor(s / 3600)}h` : `${Math.floor(s / 86400)}d`;
}

/** How long ago an ISO time was, as shortSpan; empty for none. */
export function ago(iso: string | null | undefined, now = Date.now()): string {
  return iso ? shortSpan((now - Date.parse(iso)) / 1000) : '';
}

/** How long until an ISO time, as shortSpan; empty for none. */
export function until(iso: string | null | undefined, now = Date.now()): string {
  return iso ? shortSpan((Date.parse(iso) - now) / 1000) : '';
}

/** "2 h 10 m", "45 m", "3 d 4 h": the two biggest units that are not zero; "under a minute" below half a minute. */
export function span(ms: number): string {
  const m = Math.max(0, Math.round(ms / 60_000));
  if (m < 1) return 'under a minute';
  const d = Math.floor(m / 1440);
  const h = Math.floor((m % 1440) / 60);
  const min = m % 60;
  if (d) return h ? `${d} d ${h} h` : `${d} d`;
  if (h) return min ? `${h} h ${min} m` : `${h} h`;
  return `${min} m`;
}

const valid = (iso: string): Date | null => {
  const d = new Date(iso);
  return Number.isNaN(+d) ? null : d;
};

/** The time of day, "21:42" (24 hours); empty for a string that is not a date. */
export function clockTime(iso: string): string {
  return valid(iso)?.toLocaleTimeString(APP_LOCALE, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }) ?? '';
}

/** The weekday and time of day, "Fri 09:00"; empty for a string that is not a date. */
export function dayClock(iso: string): string {
  return valid(iso)?.toLocaleString(APP_LOCALE, { weekday: 'short', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }) ?? '';
}

/** Month, day and time, "Oct 15, 21:42"; empty for a string that is not a date. */
export function dateTime(iso: string): string {
  return (
    valid(iso)?.toLocaleString(APP_LOCALE, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }) ?? ''
  );
}

/** A short time since `iso`, for tight spots like a sidebar row: now, 5m, 3h, 2d, then the date (11/2,
 * with the year once it is not this year's). A time in the future reads now. */
export function agoOrDate(iso: string, now: number = Date.now()): string {
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return '';
  const s = Math.max(0, (now - t) / 1000);
  if (s < 60) return 'now';
  if (s < 7 * 86400) return shortSpan(Math.floor(s));
  const d = new Date(t);
  const md = `${d.getMonth() + 1}/${d.getDate()}`;
  return d.getFullYear() === new Date(now).getFullYear() ? md : `${d.getFullYear()}/${md}`;
}

/** A date as month and day: Nov 2. */
export const day = (iso: string) => new Date(iso).toLocaleDateString(APP_LOCALE, { month: 'short', day: 'numeric' });

/** A time today as its clock (14:02), an older one with its day first (Nov 2 14:02). */
export function clockOrDay(iso: string): string {
  const hm = clockTime(iso);
  return new Date(iso).toDateString() === new Date().toDateString() ? hm : `${day(iso)} ${hm}`;
}

/** Milliseconds left as a countdown: 4:05. */
export const countdown = (ms: number) => `${Math.floor(ms / 60000)}:${String(Math.floor(ms / 1000) % 60).padStart(2, '0')}`;

/** The weekday, "Fri". */
export const weekday = (iso: string) => new Date(iso).toLocaleDateString(APP_LOCALE, { weekday: 'short' });

/** The day of the month, "20". */
export const dayOfMonth = (iso: string) => new Date(iso).toLocaleDateString(APP_LOCALE, { day: 'numeric' });

/** The hour as a tick label, "06:00" (24 hours). */
export const hourOfDay = (d: Date) => d.toLocaleTimeString(APP_LOCALE, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });

/** `12m` for a turn that began at `since`, `<1m` before the first minute. */
export function turnMinutes(since: string | null, now = Date.now()): string {
  const m = since ? Math.floor((now - Date.parse(since)) / 60_000) : 0;
  return m < 1 ? '<1m' : `${m}m`;
}

/** Whole days from `ms` rounded up, as "1 day" or "3 days". */
export function daysText(ms: number): string {
  const n = Math.ceil(ms / 86_400_000);
  return `${n} ${n === 1 ? 'day' : 'days'}`;
}

/** A time box's length as its clock words it: "< 1m", "4m", "1h 40m". */
export const shortLength = (seconds: number): string => (seconds < 60 ? '< 1m' : span(seconds * 1000).replace(/ ([dhm])\b/g, '$1'));
