// Settings > Notifications: which events raise one and how (the daemon's settings, for every device), and a test.
import { useWrite } from '@handline/app-data';
import { useSettingList, valueOf } from '#src/settings/data/settingItem.ts';
import type { SettingItem } from '#src/settings/RegistryRow.tsx';
import { Bell } from 'lucide-react';
import { useOnboarding } from '#src/onboarding/data/progress.ts';
import { Block, Setting } from '#src/settings/Meter.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';

/** The settings that say when a notice is raised; the others are how notices come (Sound). */
const EVENTS = new Set(['push_allow', 'push_decide', 'push_review', 'push_done', 'push_by_hand']);

type Switch = {
  k: { key: string; title: string };
  on: boolean;
  busy: boolean;
  set: (on: boolean) => void;
};
const SWITCH = ({ k, on, busy, set }: Switch) => (
  <Setting key={k.key} title={k.title}>
    <Toggle label={k.title} on={on} disabled={busy} onChange={set} />
  </Setting>
);

export function NotificationsTab() {
  const o = useOnboarding();
  const { items, ready } = useSettingList();
  const save = useWrite('setting.set');
  const busy = !ready || save.isPending;
  const rows = items.filter((s) => s.group === 'Notifications' && s.kind === 'bool');
  const row = (s: SettingItem) =>
    SWITCH({
      k: { key: s.key, title: s.label },
      on: valueOf(s) !== false,
      busy,
      set: (on) => save.mutate({ key: s.key, value: on }),
    });
  const sendTestNotification = () => {
    try {
      new Notification('Handline', { body: 'Test notification' });
    } catch {
      // Some platforms only show them from a service worker.
    }
  };
  return (
    <SettingsPage keep="settings-notifications" title="Notifications">
      <Block title="Tell me when">{rows.filter((s) => EVENTS.has(s.key)).map(row)}</Block>
      <Block title="How">
        {rows.filter((s) => !EVENTS.has(s.key)).map(row)}
        <Setting title="Test notification">
          <div className="flex gap-2">
            {o.notify === 'default' && (
              <Button variant="primary" icon={<Bell />} onClick={() => void o.askNotify()}>
                Allow notifications
              </Button>
            )}
            <Button disabled={o.notify !== 'granted'} onClick={sendTestNotification}>
              Send
            </Button>
          </div>
        </Setting>
      </Block>
    </SettingsPage>
  );
}
