/* eslint-disable handline/copy -- the owner-approved Settings design's words */
// Settings > Notifications: which events raise one and how (the daemon's settings, for every device).
import { useWrite } from '@handline/app-data';
import { useSettingList, valueOf } from '#src/settings/data/settingItem.ts';
import type { SettingItem } from '#src/settings/RegistryRow.tsx';
import { Bell, BellOff, ExternalLink, Volume2 } from 'lucide-react';
import { openPane } from '#src/settings/data/macGrants.ts';
import { useOnboarding } from '#src/onboarding/data/progress.ts';
import { Block, Setting } from '#src/settings/Meter.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';

/** The settings that say when a notice is raised; the others are how notices come (Sound). */
const EVENTS = new Set(['push_allow', 'push_decide', 'push_review', 'push_done', 'push_by_hand']);

type Switch = {
  k: { key: string; title: string; note?: string };
  on: boolean;
  busy: boolean;
  set: (on: boolean) => void;
};
const SWITCH = ({ k, on, busy, set }: Switch) => (
  <Setting key={k.key} title={k.title} note={k.note}>
    <Toggle label={k.title} on={on} disabled={busy} onChange={set} />
  </Setting>
);

/** When each one comes, in a line under its name. */
const WHEN: Record<string, string> = {
  push_allow: 'When an agent asks to run something it needs your yes for',
  push_decide: 'When an agent needs you to choose before it goes on',
  push_review: 'When work is ready for you to look at',
  push_done: 'When an agent finishes the task it was on',
  push_by_hand: 'When an agent needs something only you can do',
  push_sound: 'A sound plays with each notice',
};

export function NotificationsTab() {
  const o = useOnboarding();
  const { items, ready } = useSettingList();
  const save = useWrite('setting.set');
  const busy = !ready || save.isPending;
  const rows = items.filter((s) => s.group === 'Notifications' && s.kind === 'bool');
  const row = (s: SettingItem) =>
    SWITCH({
      k: { key: s.key, title: s.label, note: WHEN[s.key] },
      on: valueOf(s) !== false,
      busy,
      set: (on) => save.mutate({ key: s.key, value: on }),
    });
  return (
    <SettingsPage keep="settings-notifications" title="Notifications" about="Which events raise a notice, for every device.">
      {o.notify === 'denied' && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border bg-bg px-4 py-3">
          <span className="flex items-center gap-2 text-sm text-fg">
            <BellOff size={16} className="shrink-0 text-warning-text" />
            macOS is blocking notifications from Handline
          </span>
          <Button icon={<ExternalLink />} onClick={() => void openPane('notifications')}>
            Open System Settings
          </Button>
        </div>
      )}
      {o.notify === 'default' && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border bg-bg px-4 py-3">
          <span className="flex items-center gap-2 text-sm text-fg">
            <Bell size={16} className="shrink-0 text-muted" />
            Notifications are not allowed yet
          </span>
          <Button variant="primary" icon={<Bell />} onClick={() => void o.askNotify()}>
            Allow notifications
          </Button>
        </div>
      )}
      <Block title="Tell me when" icon={<Bell size={16} />}>
        {rows.filter((s) => EVENTS.has(s.key)).map(row)}
      </Block>
      <Block title="How" icon={<Volume2 size={16} />}>
        {rows.filter((s) => !EVENTS.has(s.key)).map(row)}
      </Block>
    </SettingsPage>
  );
}
