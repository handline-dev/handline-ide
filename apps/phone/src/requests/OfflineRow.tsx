// A device offline for an hour with tasks waiting on it. Its sheet opens from the row or its button: there is no page in between.
import { useNavigation } from '@react-navigation/native';
import { ArrowLeftRight, CloudOff } from 'lucide-react-native';
import { ago, laterWhen, type LaterAt } from '@handline/app-core/shared';
import { tasksWait, useTakeOverChoices } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import type { RequestsViewRow } from '@handline/client';
import { LaterSwipe } from '#src/requests/LaterSwipe.tsx';
import { NeedRow } from '#src/requests/NeedRow.tsx';
import { Button } from '#src/ui/Button.tsx';

type Offline = NonNullable<RequestsViewRow['offline_device']>;

export function OfflineRow({ p, device, off }: { p: RequestsViewRow; device: Offline; off?: LaterAt }) {
  const nav = useNavigation();
  const now = useNow().valueOf();
  const { since, tasks } = device;
  useTakeOverChoices(tasks); // read ahead, so the sheet opens with its rows
  const open = () => nav.navigate('TakeOver', { tasks });
  const line = [ago(since, now), tasksWait(tasks.length), off && `until ${laterWhen(off, now)}`].filter(Boolean).join(' · ');
  return (
    <LaterSwipe p={p} off={off}>
      {(menu) => (
        <NeedRow icon={CloudOff} title={p.title} line={line} onPress={open} onLongPress={menu}>
          <Button label="Change device" icon={ArrowLeftRight} tone="primary" onPress={open} />
        </NeedRow>
      )}
    </LaterSwipe>
  );
}
