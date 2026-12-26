/* eslint-disable handline/copy -- the owner-approved Settings design's words */
// Settings > Notifications > When: how often notices are gathered, and the days and hours with none (this Mac only).
import type { ShellNotices, ShellNoticeSettings } from '#src/settings/noticeTypes.ts';
import { Clock } from 'lucide-react';
import { Block, Setting } from '#src/settings/Meter.tsx';
import { Select } from '#src/ui/Field.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';

const EVERY: { value: ShellNoticeSettings['notice_every']; label: string }[] = [
  { value: 0, label: 'Right away' },
  { value: 30, label: 'Every 30 min' },
  { value: 45, label: 'Every 45 min' },
  { value: 60, label: 'Every hour' },
  { value: 120, label: 'Every 2 hours' },
  { value: 180, label: 'Every 3 hours' },
];
const DAYS = [
  { day: 1, letter: 'M', name: 'Monday' },
  { day: 2, letter: 'T', name: 'Tuesday' },
  { day: 3, letter: 'W', name: 'Wednesday' },
  { day: 4, letter: 'T', name: 'Thursday' },
  { day: 5, letter: 'F', name: 'Friday' },
  { day: 6, letter: 'S', name: 'Saturday' },
  { day: 0, letter: 'S', name: 'Sunday' },
];
const HOURS = Array.from({ length: 24 }, (_, h) => `${String(h).padStart(2, '0')}:00`);

const clock = (iso: string) => new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false });

function deliverNote(n: ShellNotices) {
  if (n.notice_every === 0) return 'Each notice as it happens';
  const { next_at, waiting } = n.notice_next;
  const gathered = 'Gathered into one notice';
  const sooner = 'or sooner when every agent stops';
  return next_at ? `${gathered} · next at ${clock(next_at)}, ${waiting} waiting · ${sooner}` : `${gathered} · ${sooner}`;
}

export function NoticeWhen({
  notices,
  busy,
  set,
}: {
  notices: ShellNotices;
  busy: boolean;
  set: (change: Partial<ShellNoticeSettings>) => void;
}) {
  const hours = notices.notice_quiet_hours;
  const days = notices.notice_quiet_days;
  return (
    <Block title="When" icon={<Clock size={16} />} note="On this Mac. Your iPhone sets its own in the app.">
      <Setting title="Deliver" note={deliverNote(notices)}>
        <Select
          aria-label="Deliver"
          value={notices.notice_every}
          disabled={busy}
          onChange={(e) => set({ notice_every: Number(e.target.value) as ShellNoticeSettings['notice_every'] })}
          wrap="w-auto"
        >
          {EVERY.map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </Select>
      </Setting>
      <Setting title="Quiet days" note="No notices all day; they come the next morning">
        <div role="group" aria-label="Quiet days" className="flex gap-1">
          {DAYS.map(({ day, letter, name }) => {
            const on = days.includes(day);
            return (
              <button
                key={day}
                type="button"
                aria-pressed={on}
                aria-label={name}
                disabled={busy}
                onClick={() => set({ notice_quiet_days: on ? days.filter((d) => d !== day) : [...days, day] })}
                className={`size-7 rounded-full border text-xs outline-none focus-visible:ring-2 focus-visible:ring-accent disabled:opacity-50 ${on ? 'border-accent bg-selected text-fg' : 'border-border text-muted'}`}
              >
                {letter}
              </button>
            );
          })}
        </div>
      </Setting>
      <Setting title="Quiet hours" note="Notices wait until quiet hours end">
        <div className="flex items-center gap-2">
          <Select
            aria-label="Quiet hours from"
            value={hours.from}
            disabled={busy}
            onChange={(e) => set({ notice_quiet_hours: { ...hours, from: e.target.value } })}
            wrap="w-auto"
          >
            {HOURS.map((h) => (
              <option key={h}>{h}</option>
            ))}
          </Select>
          <span className="text-sm text-muted">to</span>
          <Select
            aria-label="Quiet hours to"
            value={hours.to}
            disabled={busy}
            onChange={(e) => set({ notice_quiet_hours: { ...hours, to: e.target.value } })}
            wrap="w-auto"
          >
            {HOURS.map((h) => (
              <option key={h}>{h}</option>
            ))}
          </Select>
          <Toggle label="Quiet hours" on={hours.on} disabled={busy} onChange={(on) => set({ notice_quiet_hours: { ...hours, on } })} />
        </div>
      </Setting>
    </Block>
  );
}
