// The day an agent dates its ask to a person from (task.comment.add from), read and refused as the daemon does (turnfrom.go).
import { invalidParams } from '#src/errors.ts';

const WANTS =
  'from is the day the person can first act on it, and one to come: 2026-12-18 is 09:00 that day, 2026-12-18T14:00 a time of it. ' +
  'For an outside wait with no day (a reply, a review), give the day to check again';

/** A day, then no time, a time on this machine's clock, or one with seconds and a zone. */
const FORM = /^(\d{4}-\d\d-\d\d)(?:[T ]((?:[01]\d|2[0-3]):[0-5]\d)|T((?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)))?$/;
const DAY_STARTS = '09:00';

/** The time `s` names, null when it reads as none; JavaScript would roll a day that does not exist over into the next month. */
function timeOf(s: string): Date | null {
  const [, day, local, zoned] = FORM.exec(s) ?? [];
  if (!day || new Date(day).getUTCDate() !== Number(day.slice(8))) return null;
  const at = new Date(`${day}T${zoned ?? local ?? DAY_STARTS}`);
  return Number.isNaN(at.getTime()) ? null : at;
}

/** The time the turn `p` gives is dated from, undefined when none is: a day or a time on this machine's clock, or an RFC 3339 time. */
export function turnFrom(p: Record<string, unknown>, now: string): string | undefined {
  if (p.from === undefined || p.from === null) return undefined;
  if (typeof p.from !== 'string') throw invalidParams('from is text', 'from');
  const s = p.from.trim();
  if (!s) return undefined;
  if (p.turn !== 'human') throw invalidParams(`from goes with a turn to a person: ${WANTS}`, 'from');
  const at = timeOf(s);
  if (!at) throw invalidParams(WANTS, 'from');
  if (at.getTime() <= Date.parse(now)) throw invalidParams(`${s} has passed: ${WANTS}`, 'from');
  return at.toISOString();
}
