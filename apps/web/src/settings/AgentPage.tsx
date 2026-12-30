// One agent's settings, the same page from its tab and from Settings: its spend and own values, its memory and what it learned (a row each,
// opening the list in the page's place), its schedules, what its sandbox allows and what it reaches.
import { Linked } from '#src/ui/Markdown.tsx';
import { count, day } from '@handline/app-core/shared';
import type { ComponentProps } from 'react';
import { undoable, useLessons, useWrite } from '@handline/app-data';
import { ChevronDown, Lightbulb, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { Block } from '#src/settings/Meter.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { ListRows, Memory, Role, type AgentList } from '#src/settings/AgentContext.tsx';
import { AllowRules } from '#src/settings/AllowRules.tsx';
import { Sandbox } from '#src/settings/SandboxBlock.tsx';
import { Schedules } from '#src/settings/Schedules.tsx';
import { AgentReach, AgentValues } from '#src/settings/AgentSettings.tsx';
import { DeviceLine } from '#src/settings/DeviceControls.tsx';
import { useAgentDevice } from '#src/settings/data/devices.ts';
import { BackLink, SettingsBar } from '#src/settings/SettingsBar.tsx';
import { useKept } from '@handline/app-react';

/** Lessons shown before the rest fold into "N more". */
const SHOWN = 8;

/** `bar`: Settings' navigation bar over the page, its title the agent's name; over an open list a link by that name leads to the page. */
export function AgentPage({ agent, bar }: { agent: string; bar?: ComponentProps<typeof SettingsBar> & { title: string } }) {
  const device = useAgentDevice(agent);
  const [list, setList] = useKept<AgentList | undefined>(`settings-list:${agent}`, undefined);
  const close = () => setList(undefined);
  if (list)
    return (
      <SettingsPage key={list} keep={`settings-agent-${agent}-${list}`} bar={<BackLink to={bar?.title ?? 'Settings'} back={close} />}>
        {list === 'memory' ? <Memory agent={agent} /> : <Lessons agent={agent} />}
      </SettingsPage>
    );
  return (
    <SettingsPage key="page" keep={`settings-agent-${agent}`} bar={bar && <SettingsBar {...bar} />} top={bar ? 'pt-3' : 'pt-6'}>
      {device && <DeviceLine device={device} />}
      <AgentValues agent={agent} />
      <Role agent={agent}>
        <ListRows agent={agent} open={setList} />
      </Role>
      <Schedules agent={agent} />
      <AllowRules agent={agent} />
      <Sandbox agent={agent} />
      <AgentReach agent={agent} />
    </SettingsPage>
  );
}

/** An agent's lessons, or the founder's preferences (`founder`, kept by the agents), each removable. */
export function Lessons({ agent, founder = false }: { agent: string; founder?: boolean }) {
  const lessons = useLessons(agent);
  const remove = useWrite('lesson.remove');
  const [all, setAll] = useState(false);
  // A removal waits a few seconds for an Undo with its row where it was, so the rows below do not move under the pointer.
  const [held, setHeld] = useState<number[]>([]);
  const release = (id: number) => setHeld((h) => h.filter((x) => x !== id));
  const items = lessons.data?.items ?? [];
  const shown = all ? items : items.slice(0, SHOWN);
  return (
    <Block
      icon={<Lightbulb size={16} />}
      title={founder ? `Your preferences · ${items.length}` : `What it learned · ${count(items.length, 'lesson')}`}
    >
      {lessons.data && !items.length && (
        <p className="px-4 py-2.5 text-sm text-muted">{founder ? 'None yet' : 'None yet · one per Send back'}</p>
      )}
      {!!shown.length && (
        <ul className="flex flex-col">
          {shown.map((l) => {
            const going = held.includes(l.id);
            const drop = () => {
              setHeld((h) => [...h, l.id]);
              void undoable(founder ? 'Remove preference' : 'Remove lesson').then((sent) =>
                sent ? remove.mutate({ id: l.id }, { onError: () => release(l.id) }) : release(l.id),
              );
            };
            return (
              <li
                key={l.id}
                className="group flex items-center gap-3 border-t border-border px-4 py-2.5 first:border-t-0 hover:bg-hover/30"
              >
                <span className={`flex min-w-0 flex-1 flex-col ${going ? 'line-through opacity-50' : ''}`}>
                  <span className="text-sm text-fg">{l.text}</span>
                  <span className="text-xs text-muted">
                    {l.task != null && <Linked text={founder ? `T${l.task}` : `Sent back on T${l.task}`} />}
                    {l.task != null && ' · '}
                    {day(l.created_at)}
                  </span>
                </span>
                <IconButton
                  label={founder ? 'Remove this preference' : 'Remove this lesson'}
                  className="opacity-0 group-hover:opacity-100 focus-visible:opacity-100"
                  disabled={going}
                  onClick={drop}
                >
                  <Trash2 size={14} />
                </IconButton>
              </li>
            );
          })}
        </ul>
      )}
      {items.length > SHOWN && (
        <button
          type="button"
          onClick={() => setAll(!all)}
          className="flex min-h-11 items-center justify-center gap-1 text-sm text-muted hover:text-fg"
        >
          <ChevronDown size={14} className={all ? 'rotate-180' : ''} />
          {all ? 'Fewer' : `${items.length - SHOWN} more`}
        </button>
      )}
    </Block>
  );
}
