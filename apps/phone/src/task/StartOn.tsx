// Start now on a task that waits to start, and the sheet it opens: a press on a row picks a device, and the button below starts the task there.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { ArrowLeftRight, Play } from 'lucide-react-native';
import { useEffect, useState } from 'react';
import { pickable, useStartNow, useTask } from '@handline/app-data';
import type { TaskDetail } from '@handline/client';
import { DeviceSheet } from '#src/task/RunOn.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Pill } from '#src/ui/Pill.tsx';

type Props = { task: TaskDetail | undefined; primary?: boolean; offline?: boolean; on?: string };

/** Nothing where the task is not the reader's to start. `primary`: in a bar, with its icon; `offline`: what holds it is its device, and
 * another one starts it; `on`: the device the sheet opens picked. */
export function StartNow({ task, primary, offline, on }: Props) {
  const nav = useNavigation();
  const at = useStartNow(task);
  if (!task || !at) return null;
  const icon = offline ? ArrowLeftRight : Play;
  return (
    <Pill
      primary={primary}
      icon={primary ? icon : undefined}
      label={offline ? 'Change device' : 'Start now'}
      onPress={() => nav.navigate('StartOn', { task: task.id, on })}
    />
  );
}

export function StartOn({ route }: StaticScreenProps<{ task: number; on?: string }>) {
  const nav = useNavigation();
  const task = useTask(route.params.task).data;
  const at = useStartNow(task);
  const now = at && { choices: [...at.shared, ...at.own], foot: at.foot };
  // The last ones stay while the sheet closes.
  const [last, setLast] = useState(now);
  if (now && JSON.stringify(now) !== JSON.stringify(last)) setLast(now);
  const choices = last?.choices ?? [];
  // Kept from the first choices read: later ones move no check.
  const [start, setStart] = useState<string>();
  const open = pickable(choices);
  const first = (open.find((c) => c.to === route.params.on) ?? open[0])?.to;
  if (!start && first) setStart(first);
  const [pressed, setPressed] = useState<string>();
  // One that dropped out is found no more, so nothing is picked.
  const picked = pickable(choices).find((c) => c.to === (pressed ?? start))?.to;
  const go = () => {
    if (!at || !picked || !nav.isFocused()) return; // once: a second would close the screen under it
    at.start(picked);
    nav.goBack();
  };
  // A task that started or ended while this was open waits no more.
  const over = !!last && !at;
  useEffect(() => {
    if (over && nav.isFocused()) nav.goBack();
  }, [over, nav]);
  return (
    <DeviceSheet
      title="Start on"
      close={() => nav.isFocused() && nav.goBack()}
      choices={choices}
      picked={picked}
      pick={setPressed}
      foot={last?.foot}
    >
      <Button tone="primary" label="Start" icon={Play} disabled={!picked} onPress={go} />
    </DeviceSheet>
  );
}
