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

/** A sample notice per event, under its row; a setting with none (Sound) is how notices come, not when. */
const SAMPLE: Record<string, readonly [string, string]> = {
  push_allow: ['Allow a command · shop', 'api: Add the refund endpoint'],
  push_decide: ['Decide · shop', 'lead: Which payment provider first?'],
  push_review: ['Review · shop', 'web: Fix the cart overflow on phones'], // copy-ok: a sample task title
  push_done: ['Done · shop', 'web: Fix the cart overflow on phones'], // copy-ok: a sample task title
  push_by_hand: ['Do by hand · shop', 'api: Log in to the payment dashboard'], // copy-ok: a sample task title
};

type Switch = {
  k: { key: string; title: string; sample?: readonly [string, string] };
  on: boolean;
  busy: boolean;
  set: (on: boolean) => void;
};
const SWITCH = ({ k, on, busy, set }: Switch) => (
  <Setting
    key={k.key}
    title={k.title}
    note={
      k.sample && (
        <>
          {k.sample[0]}
          <br />
          {k.sample[1]}
        </>
      )
    }
  >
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
      k: { key: s.key, title: s.label, sample: SAMPLE[s.key] },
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
      <Block title="Tell me when">{rows.filter((s) => SAMPLE[s.key]).map(row)}</Block>
      <Block title="How">
        {rows.filter((s) => !SAMPLE[s.key]).map(row)}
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
