import { effortLabel, listedModel, modelGroups, modelWord, saysTool, toolOfModel, type ToolModel } from '@handline/app-core/shared';
import { EFFORTS, switchName, useAgentDetail, useAgentOptions, useServes } from '@handline/app-data';
import { ChevronDown } from 'lucide-react';
import { useRef } from 'react';
import { EffortRow } from '#src/models/EffortRow.tsx';
import { ModelItems } from '#src/models/ModelItems.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';
import { MenuHeading, MenuRule } from '#src/chat/agent/menuParts.tsx';
import { useSwitchAsk } from '#src/chat/agent/SettingSwitch.tsx';
import { useSetOne } from '#src/settings/data/setOne.ts';

type Effort = (typeof EFFORTS)[number];

/** An agent's or a helper's model and effort, in its message box and on its task: a menu changes either, and a model of another tool moves
 * it there. What shows is what it runs until a switch is done. "Switch now" takes a change that waits for its next start at once. */
export function ModelChip({ agent }: { agent: string }) {
  const chip = useRef<HTMLButtonElement>(null);
  const detail = useAgentDetail(agent).data;
  const one = useSetOne(agent);
  const { served } = useServes('setting.set');
  const moveServed = useServes('agent.move_now').served;
  const sw = useSwitchAsk(agent);
  const options = useAgentOptions(agent);
  if (!detail || options.isLoading) return null;
  const model = sw.model ?? null;
  const effort = sw.effort ?? null;
  const { model: nextModel, effort: nextEffort } = sw.next;
  const waits = !sw.held && !!(nextModel || nextEffort);
  const models = options.data?.tool_models ?? [];
  const tools = options.data?.tools ?? [];
  const own = model ? toolOfModel(models, model) : 'claude';
  const groups = modelGroups({ models, tools, own, model, efforts: EFFORTS });
  const listed = model ? listedModel(models, model) : undefined;
  const word = model ? modelWord(model, listed) : 'Model';
  const title = models.find((m) => m.tool === own)?.tool_title;
  const takes = listed?.efforts ?? EFFORTS;
  const levels = EFFORTS.filter((e) => takes.includes(e));
  const toolFor = (id: string) => (toolOfModel(models, id) === own ? undefined : toolOfModel(models, id));
  const pickModel = (m: ToolModel) =>
    void sw.pick(chip.current, { model: m.id, tool: m.tool === own ? undefined : m.tool }, () => one.set('model', m.id, { agent }));
  const pickEffort = (e: Effort) => void sw.pick(chip.current, { effort: e }, () => one.set('effort', e, { agent }));
  const next = switchName({ model: nextModel, effort: nextEffort, tool: nextModel && toolFor(nextModel) }, sw.names);
  return (
    <Menu
      trigger={
        <button
          ref={chip}
          type="button"
          disabled={!served}
          title={[title, word, waits && 'from its next start'].filter(Boolean).join(' · ')}
          // An account added since may bring another tool.
          onClick={() => void options.refetch()}
          className="flex h-7 items-center gap-1 rounded-md px-2 text-xs whitespace-nowrap text-muted outline-none hover:bg-hover/30 hover:text-fg focus-visible:ring-2 focus-visible:ring-accent data-[popup-open]:text-fg"
        >
          {saysTool(tools, [own]) && <ToolLogo tool={own} size={14} />}
          {word}
          {effort && levels.length > 0 && <span>· {effortLabel(effort)}</span>}
          {waits && <span className="size-1.5 rounded-full bg-warning" aria-label="from its next start" />}
          <ChevronDown size={12} />
        </button>
      }
    >
      <div className="w-66">
        <ModelItems groups={groups} current={listed?.id ?? model ?? undefined} onPick={pickModel} />
        {levels.length > 0 && (
          <>
            <MenuRule />
            <EffortRow levels={levels} value={effort} onPick={pickEffort} />
          </>
        )}
        {waits && (
          <>
            <MenuRule />
            <MenuHeading>From its next start</MenuHeading>
            {moveServed && sw.offered && detail.session_open && (
              <MenuItem onClick={() => chip.current && void sw.askNow(chip.current, next)}>Switch now</MenuItem>
            )}
          </>
        )}
      </div>
    </Menu>
  );
}
