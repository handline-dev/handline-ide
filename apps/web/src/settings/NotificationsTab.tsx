// Settings > Notifications: which events raise one and how (the daemon's settings, for every device), and a test.
import { useSetOne } from '#src/settings/data/setOne.ts';
import { useSettings, why } from '@handline/app-data';
import { Bell } from 'lucide-react';
import { useOnboarding } from '#src/onboarding/data/progress.ts';
import { Block, Setting } from '#src/settings/Meter.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';

const HOW = [
  { key: 'push_only_away', title: 'Only when Handline is not in front', on: false },
  { key: 'push_sound', title: 'Play a sound', on: true },
] as const satisfies readonly { key: string; title: string; on: boolean }[];

const KINDS = [
  { key: 'push_task_done', title: 'An agent finished its task' },
  { key: 'push_prompt_asked', title: 'An agent asks you something or waits for approval' },
  { key: 'push_stall', title: 'An agent hit an error or stopped' },
  { key: 'push_account_out', title: 'An account ran out of usage' },
] as const;

export function NotificationsTab() {
  const o = useOnboarding();
  const settings = useSettings();
  const save = useSetOne();
  const values: Record<string, unknown> = settings.data?.values ?? {};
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
        {KINDS.map((k) => (
          <Setting key={k.key} title={k.title}>
            <Toggle
              label={k.title}
              on={values[k.key] !== false}
              disabled={!settings.isSuccess || save.isPending}
              onChange={(on) => save.set(k.key, on)}
            />
          </Setting>
        ))}
      </Block>
      <Block title="How">
        {HOW.map((k) => {
          const v = values[k.key];
          return (
            <Setting key={k.key} title={k.title}>
              <Toggle
                label={k.title}
                on={typeof v === 'boolean' ? v : k.on}
                disabled={!settings.isSuccess || save.isPending}
                onChange={(on) => save.set(k.key, on)}
              />
            </Setting>
          );
        })}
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
