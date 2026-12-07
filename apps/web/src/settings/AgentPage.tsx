import { day } from '#src/format/time.ts';
import { count } from '#src/format/count.ts';
// Settings › Agents › one agent: what it learned (its lessons, each removable), the messages it is sent on a schedule, what its sandbox allows
// (SandboxBlock).
import { useLessons, useWrite, why } from '@handline/app-data';
import { ChevronDown, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { Block, Setting } from '#src/settings/Meter.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { Toggle } from '#src/ui/Toggle.tsx';
import { Memory, Role } from '#src/settings/AgentContext.tsx';
import { AllowRules } from '#src/settings/AllowRules.tsx';
import { Sandbox } from '#src/settings/SandboxBlock.tsx';
import { Schedules } from '#src/settings/Schedules.tsx';
import { CompactionSettings, QuietSettings } from '#src/settings/Compaction.tsx';
import { ScreenCaptureAgent } from '#src/settings/ScreenCapture.tsx';
import { DeviceLine } from '#src/settings/DeviceControls.tsx';
import { useAgentDevice } from '#src/settings/data/devices.ts';
import { useAccountPin } from '#src/chat/agent/accountPin.ts';

/** Lessons shown before the rest fold into "N more". */
const SHOWN = 8;

export function AgentPage({ agent }: { agent: string }) {
  const device = useAgentDevice(agent);
  return (
    <SettingsPage keep={`settings-agent-${agent}`}>
      {device && <DeviceLine device={device} />}
      <Role agent={agent} />
      <Memory agent={agent} />
      <Lessons agent={agent} />
      <Schedules agent={agent} />
      <AllowRules agent={agent} />
      <AccountPin agent={agent} />
      <Sandbox agent={agent} />
      <ScreenCaptureAgent agent={agent} />
      <CompactionSettings agent={agent} />
      <QuietSettings agent={agent} />
    </SettingsPage>
  );
}

/** An agent's lessons, or the founder's preferences (`founder`, kept by the agents and read by every one), each removable. */
export function Lessons({ agent, founder = false }: { agent: string; founder?: boolean }) {
  const lessons = useLessons(agent);
  const remove = useWrite('lesson.remove');
  const [all, setAll] = useState(false);
  const items = lessons.data?.items ?? [];
  const shown = all ? items : items.slice(0, SHOWN);
  return (
    <Block
      title={founder ? `Your preferences · ${items.length}` : `What it learned · ${count(items.length, 'lesson')}`}
      note={founder ? 'What you said you want. Every agent follows these.' : undefined}
    >
      {lessons.data && !items.length && (
        <p className="text-sm text-muted">
          {founder
            ? 'None yet. When you tell an agent how you want something done, it keeps it here.'
            : 'Nothing yet. When you send its work back, it keeps one lesson from your note.'}
        </p>
      )}
      {!!shown.length && (
        <ul className="-mx-2 flex flex-col">
          {shown.map((l) => (
            <li key={l.id} className="group flex items-center gap-3 border-t border-border px-2 py-2 first:border-t-0 hover:bg-hover/30">
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="text-sm text-fg">{l.text}</span>
                <span className="text-xs text-muted">
                  {[l.task != null && (founder ? `T${l.task}` : `Sent back on T${l.task}`), day(l.created_at)].filter(Boolean).join(' · ')}
                </span>
              </span>
              <IconButton
                label={founder ? 'Remove this preference' : 'Remove this lesson'}
                className="opacity-0 group-hover:opacity-100 focus-visible:opacity-100"
                disabled={remove.isPending}
                onClick={() => remove.mutate({ id: l.id }, { onError: (e) => toastFailed('Did not remove', e) })}
              >
                <Trash2 size={14} />
              </IconButton>
            </li>
          ))}
        </ul>
      )}
      {items.length > SHOWN && (
        <button type="button" onClick={() => setAll(!all)} className="flex items-center gap-1 self-start text-xs text-muted hover:text-fg">
          <ChevronDown size={14} className={all ? 'rotate-180' : ''} />
          {all ? 'Fewer' : `${items.length - SHOWN} more`}
        </button>
      )}
    </Block>
  );
}

/** Whether the daemon may move the agent to another account near a limit, or it stays on its own and waits for the reset. */
function AccountPin({ agent }: { agent: string }) {
  const pin = useAccountPin(agent);
  if (!pin.ready) return null;
  return (
    <Block title="Account">
      <Setting title="Pin to this account">
        <Toggle label="Pin to this account" on={pin.pinned} disabled={pin.saving} onChange={pin.set} />
      </Setting>
      {!!pin.error && (
        <p className="text-xs text-danger" role="alert">
          {why(pin.error)}
        </p>
      )}
    </Block>
  );
}
