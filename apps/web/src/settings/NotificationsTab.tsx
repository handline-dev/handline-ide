// Settings > Notifications: which events raise one and how (the daemon's settings, for every device), and a test.
import { useSetOne } from '#src/settings/data/setOne.ts';
import { useSettings, why } from '@handline/app-data';
import { Bell } from 'lucide-react';
import { useOnboarding } from '#src/onboarding/data/progress.ts';
import { Block, Setting } from '#src/settings/Meter.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';

const KINDS = [
  { key: 'push_allow', title: 'Allow', sample: ['Allow a command · shop', 'api: Add the refund endpoint'] },
  { key: 'push_decide', title: 'Decide', sample: ['Decide · shop', 'lead: Which payment provider first?'] },
  { key: 'push_review', title: 'Review', sample: ['Review · shop', 'web: Fix the cart overflow on phones'] },
  { key: 'push_done', title: 'Done', sample: ['Done · shop', 'web: Fix the cart overflow on phones'] },
  { key: 'push_by_hand', title: 'Do by hand', sample: ['Do by hand · shop', 'api: Log in to the payment dashboard'] },
] as const;

const SOUND = { key: 'push_sound', title: 'Sound' } as const;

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
  const settings = useSettings();
  const save = useSetOne();
  const values: Record<string, unknown> = settings.data?.values ?? {};
  const busy = !settings.isSuccess || save.isPending;
  const sendTestNotification = () => {
    try {
      new Notification('Handline', { body: 'This is how a notification looks.' });
    } catch {
      // Some platforms only show them from a service worker.
    }
  };
  return (
    <SettingsPage keep="settings-notifications" title="Notifications">
      <Block title="Tell me when">
        {KINDS.map((k) => SWITCH({ k, on: values[k.key] !== false, busy, set: (on) => save.set(k.key, on) }))}
      </Block>
      <Block title="How">
        {SWITCH({ k: SOUND, on: values.push_sound !== false, busy, set: (on) => save.set(SOUND.key, on) })}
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
      {!!save.error && (
        <p className="text-xs text-danger" role="alert">
          {why(save.error)}
        </p>
      )}
    </SettingsPage>
  );
}
