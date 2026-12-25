// This Mac's notice settings as the Notifications screen may change them, and what it keeps (notices/schedule.ts has the rule).
import type { Fail } from '@handline/app-core/shared';
import { bad } from '#src/bridge.ts';
import type { SettingsFile } from '#src/mode.ts';
import { EVERY_MINUTES, KINDS, LEVELS, NOTICE_DEFAULTS, noticeSettingsOf, type NoticeSettings } from '#src/notices/schedule.ts';

const CLOCK = /^([01]\d|2[0-3]):([0-5]\d)$/;

/** The refusal of a change, or null when every key in it holds a value the rule knows. */
export function refusalOf(set: unknown): Fail<'bad_request'> | null {
  if (typeof set !== 'object' || set === null || Array.isArray(set)) return bad('setNotices takes an object of notice settings');
  const s = set as Record<string, unknown>;
  const list = (v: unknown, all: readonly unknown[]) => Array.isArray(v) && v.every((x) => all.includes(x));
  for (const key of Object.keys(s)) {
    if (!Object.hasOwn(NOTICE_DEFAULTS, key)) return bad(`${key} is not a notice setting`);
  }
  if ('notice_level' in s && !LEVELS.includes(s.notice_level as never))
    return bad('notice_level is everything, needs_me, nothing or custom');
  if ('notice_kinds' in s && !list(s.notice_kinds, KINDS)) return bad('notice_kinds lists allow, decide, review, by_hand or done');
  if ('notice_every' in s && !(EVERY_MINUTES as unknown[]).includes(s.notice_every))
    return bad('notice_every is 0, 30, 45, 60, 120 or 180');
  if ('notice_quiet_days' in s && !list(s.notice_quiet_days, [0, 1, 2, 3, 4, 5, 6]))
    return bad('notice_quiet_days lists weekdays 0 to 6, Sunday 0');
  if ('notice_quiet_hours' in s) {
    const q = s.notice_quiet_hours as Partial<NoticeSettings['notice_quiet_hours']> | null;
    if (!q || typeof q.on !== 'boolean' || !CLOCK.test(String(q.from)) || !CLOCK.test(String(q.to))) {
      return bad('notice_quiet_hours is { on, from: HH:MM, to: HH:MM }');
    }
  }
  return null;
}

/** What this Mac keeps of its notice settings: the defaults until the person changes one. */
export class NoticeStore {
  private file: Pick<SettingsFile, 'read' | 'write'>;
  private now: NoticeSettings;
  constructor(file: Pick<SettingsFile, 'read' | 'write'>) {
    this.file = file;
    this.now = noticeSettingsOf(file.read().notices);
  }
  get = (): NoticeSettings => this.now;
  set(change: Partial<NoticeSettings>): void {
    this.now = noticeSettingsOf({ ...this.now, ...change });
    this.file.write({ ...this.file.read(), notices: this.now });
  }
}
