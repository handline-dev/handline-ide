/* eslint-disable handline/copy -- the owner-approved Settings design's words */
// Settings > Notifications > Tell me about: one level, and under Custom the kinds one by one (this Mac's own settings).
import type { ShellNoticeSettings } from '#src/settings/noticeTypes.ts';
import { Bell } from 'lucide-react';
import { Setting } from '#src/settings/Meter.tsx';
import { ChoiceList, type ChoiceRow } from '#src/ui/ChoiceList.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';

type Level = ShellNoticeSettings['notice_level'];
type Kind = ShellNoticeSettings['notice_kinds'][number];

const LEVELS: ChoiceRow<Level>[] = [
  { value: 'everything', label: 'Everything', detail: 'Every request and every finished task' },
  { value: 'needs_me', label: 'Only what needs me', detail: 'Allow, Decide, Review and Do by hand · not Done' },
  { value: 'nothing', label: 'Nothing', detail: 'No notices; you check Requests yourself' },
  { value: 'custom', label: 'Custom', detail: 'Pick each kind' },
];

const KINDS: { kind: Kind; title: string }[] = [
  { kind: 'allow', title: 'Allow' },
  { kind: 'decide', title: 'Decide' },
  { kind: 'review', title: 'Review' },
  { kind: 'by_hand', title: 'Do by hand' },
  { kind: 'done', title: 'Done' },
];

export function NoticeLevel({
  level,
  kinds,
  busy,
  set,
}: {
  level: Level;
  kinds: Kind[];
  busy: boolean;
  set: (change: Partial<ShellNoticeSettings>) => void;
}) {
  return (
    <section className="flex flex-col gap-2">
      <h2 className="flex items-center gap-2 px-1 text-base font-semibold text-fg">
        <Bell size={16} className="text-muted" />
        Tell me about
      </h2>
      <ChoiceList rows={LEVELS} value={level} onPick={(v) => set({ notice_level: v })} label="Tell me about" />
      {level === 'custom' && (
        <div className="flex flex-col divide-y divide-border rounded-xl border border-border bg-bg">
          {KINDS.map(({ kind, title }) => (
            <Setting key={kind} title={title}>
              <Toggle
                label={title}
                on={kinds.includes(kind)}
                disabled={busy}
                onChange={(on) => set({ notice_kinds: on ? [...kinds, kind] : kinds.filter((k) => k !== kind) })}
              />
            </Setting>
          ))}
        </div>
      )}
    </section>
  );
}
