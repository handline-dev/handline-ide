// Start now: sends a task that waits to start to a device the person picks, where it starts at once.
import { useStartNow } from '@handline/app-data';
import type { TaskDetail } from '@handline/client';
import { ArrowLeftRight, ChevronDown, Play } from 'lucide-react';
import { DeviceMenu } from '#src/tools/RunsOn.tsx';
import { Button } from '#src/ui/Button.tsx';

/** Nothing where the task is not the reader's to start. `side` opens the menu upward, over a chat box. `offline`: its device is, so the
 *  button says that another one starts it. */
export function StartNow({
  task,
  side,
  primary,
  offline,
}: {
  task: TaskDetail | undefined;
  side?: 'top';
  primary?: boolean;
  offline?: boolean;
}) {
  const at = useStartNow(task);
  if (!at) return null;
  return (
    <DeviceMenu
      label="Start on"
      shared={at.shared}
      own={at.own}
      foot={at.foot}
      pick={at.start}
      onOpen={at.refresh}
      side={side}
      trigger={
        <Button variant={primary ? 'primary' : undefined} size="sm" icon={offline ? <ArrowLeftRight /> : <Play />}>
          {offline ? 'Change device' : 'Start now'}
          <ChevronDown size={14} aria-hidden />
        </Button>
      }
    />
  );
}
