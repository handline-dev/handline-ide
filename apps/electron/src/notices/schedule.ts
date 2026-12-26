// When a notice is shown on this Mac (contract/notice-schedule.json holds the rule's cases): the person's level lets some kinds through,
// and the rest wait for the next slot of the clock outside the quiet days and hours, all in the Mac's own time zone.

import type { ShellApi } from '@handline/app-core/shared';

/** What a change to the settings may hold (ShellApi.setNotices), every key here. */
export type NoticeSettings = Required<Parameters<NonNullable<ShellApi['setNotices']>>[0]>;
export type NoticeKind = NoticeSettings['notice_kinds'][number];
export type NoticeLevel = NoticeSettings['notice_level'];
/** The settings and the next batch, as the page gets them. */
export type NoticesView = NoticeSettings & { notice_next: { next_at: string | null; waiting: number } };
export const KINDS: NoticeKind[] = ['allow', 'decide', 'review', 'by_hand', 'done'];
export const LEVELS: NoticeLevel[] = ['everything', 'needs_me', 'nothing', 'custom'];
export const EVERY_MINUTES: NoticeSettings['notice_every'][] = [0, 30, 45, 60, 120, 180];

export const NOTICE_DEFAULTS: NoticeSettings = {
  notice_level: 'needs_me',
  notice_kinds: [...KINDS],
  notice_every: 0,
  notice_quiet_days: [],
  notice_quiet_hours: { on: false, from: '22:00', to: '08:00' },
};

const CLOCK = /^([01]\d|2[0-3]):([0-5]\d)$/;

/** Settings from whatever was kept or sent: each key that is valid is taken, the rest are the defaults. */
export function noticeSettingsOf(raw: unknown): NoticeSettings {
  const r = (raw ?? {}) as Partial<Record<keyof NoticeSettings, unknown>>;
  const q = (r.notice_quiet_hours ?? {}) as Partial<Record<keyof NoticeSettings['notice_quiet_hours'], unknown>>;
  const d = NOTICE_DEFAULTS;
  return {
    notice_level: LEVELS.includes(r.notice_level as NoticeLevel) ? (r.notice_level as NoticeLevel) : d.notice_level,
    notice_kinds: Array.isArray(r.notice_kinds) ? KINDS.filter((k) => (r.notice_kinds as unknown[]).includes(k)) : [...d.notice_kinds],
    notice_every: (EVERY_MINUTES as unknown[]).includes(r.notice_every)
      ? (r.notice_every as NoticeSettings['notice_every'])
      : d.notice_every,
    notice_quiet_days: Array.isArray(r.notice_quiet_days)
      ? [
          ...new Set(
            (r.notice_quiet_days as unknown[]).filter((n): n is number => Number.isInteger(n) && (n as number) >= 0 && (n as number) <= 6),
          ),
        ].sort()
      : [],
    notice_quiet_hours: {
      on: q.on === true,
      from: typeof q.from === 'string' && CLOCK.test(q.from) ? q.from : d.notice_quiet_hours.from,
      to: typeof q.to === 'string' && CLOCK.test(q.to) ? q.to : d.notice_quiet_hours.to,
    },
  };
}

/** The kinds the level lets through. */
export function allowedKinds(s: NoticeSettings): NoticeKind[] {
  if (s.notice_level === 'everything') return [...KINDS];
  if (s.notice_level === 'needs_me') return KINDS.filter((k) => k !== 'done');
  if (s.notice_level === 'nothing') return [];
  return KINDS.filter((k) => s.notice_kinds.includes(k));
}

const WEEKDAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
const formats = new Map<string, Intl.DateTimeFormat>();

/** The weekday (Sunday 0) and the minutes since midnight at an instant in the zone. */
function localOf(ms: number, tz: string): { day: number; minute: number } {
  let f = formats.get(tz);
  if (!f) {
    f = new Intl.DateTimeFormat('en-US', { timeZone: tz, hourCycle: 'h23', weekday: 'short', hour: '2-digit', minute: '2-digit' });
    formats.set(tz, f);
  }
  const part = (type: string) => f.formatToParts(ms).find((p) => p.type === type)?.value ?? '';
  return { day: WEEKDAYS.indexOf(part('weekday')), minute: Number(part('hour')) * 60 + Number(part('minute')) };
}

const clockMinutes = (hhmm: string): number => Number(hhmm.slice(0, 2)) * 60 + Number(hhmm.slice(3));

function quietAt(s: NoticeSettings, ms: number, tz: string): boolean {
  const { day, minute } = localOf(ms, tz);
  if (s.notice_quiet_days.includes(day)) return true;
  const q = s.notice_quiet_hours;
  if (!q.on) return false;
  const [from, to] = [clockMinutes(q.from), clockMinutes(q.to)];
  if (from === to) return false;
  return from < to ? minute >= from && minute < to : minute >= from || minute < to;
}

const MINUTE = 60_000;
/** Far enough to cross every quiet stretch a week of quiet days and a night can make; with all seven days quiet the notice comes at once. */
const LOOK_MINUTES = 9 * 24 * 60;

/** When a notice that opens at `ms` is shown, in epoch milliseconds. */
export function shownAt(s: NoticeSettings, tz: string, ms: number): number {
  let at = ms;
  if (s.notice_every > 0) {
    let m = Math.floor(ms / MINUTE) + 1;
    for (let i = 0; i < 2 * 24 * 60 && localOf(m * MINUTE, tz).minute % s.notice_every !== 0; i++) m++;
    at = m * MINUTE;
  }
  if (!quietAt(s, at, tz)) return at;
  let m = Math.floor(at / MINUTE) + 1;
  for (let i = 0; i < LOOK_MINUTES && quietAt(s, m * MINUTE, tz); i++) m++;
  return quietAt(s, m * MINUTE, tz) ? ms : m * MINUTE;
}

/** `shownAt` for a Mac that also shows what it holds once every agent has stopped: `calm` is the instant they had been still long enough
 * (null for not yet), and a notice that opens before it is shown then, not at its slot, unless that time is quiet, when it waits for the
 * quiet time to end as ever. A Mac that shows notices right away is unchanged. */
export function shownAtCalm(s: NoticeSettings, tz: string, when: { opened: number; calm: number | null }): number {
  const { opened: ms, calm } = when;
  const shown = shownAt(s, tz, ms);
  if (calm === null || s.notice_every === 0) return shown;
  let at = Math.max(ms, calm);
  if (quietAt(s, at, tz)) {
    let m = Math.floor(at / MINUTE) + 1;
    for (let i = 0; i < LOOK_MINUTES && quietAt(s, m * MINUTE, tz); i++) m++;
    at = m * MINUTE;
  }
  return Math.min(at, shown);
}

const LABEL: Record<NoticeKind, string> = { allow: 'Allow', decide: 'Decide', review: 'Review', by_hand: 'By hand', done: 'Done' };

/** The one notice that stands for everything held: "3 waiting", "2 Decide · 1 Done". */
export function batchText(counts: Partial<Record<NoticeKind, number>>): { title: string; body: string } {
  const lines = KINDS.flatMap((k) => ((counts[k] ?? 0) > 0 ? [`${counts[k]} ${LABEL[k]}`] : []));
  const total = KINDS.reduce((n, k) => n + (counts[k] ?? 0), 0);
  return { title: `${total} waiting`, body: lines.join(' · ') };
}
