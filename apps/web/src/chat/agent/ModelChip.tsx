import {
  effortLabel,
  effortWord,
  listedModel,
  modelGroups,
  modelWord,
  saysTool,
  toolOfModel,
  type ToolModel,
} from '@handline/app-core/shared';
import { VERBS } from '@handline/app-core/chat';
import { EFFORTS, useAgentDetail, useAgentOptions, useServes, useVerbRun } from '@handline/app-data';
import { ArrowLeftRight, ChevronDown } from 'lucide-react';
import { useRef } from 'react';
import { EffortRow } from '#src/models/EffortRow.tsx';
import { ModelItems } from '#src/models/ModelItems.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { confirmAt } from '#src/ui/confirmAt.tsx';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';
import { MenuHeading, MenuRule } from '#src/chat/agent/menuParts.tsx';
import { useSetOne } from '#src/settings/data/setOne.ts';

type Effort = (typeof EFFORTS)[number];

/** The confirm's words for a change of model or effort: a live session takes it at its next idle moment by writing a handoff note and
 *  starting a new conversation on it. `tool` is the other tool the model moves the agent to. */
export function restartWords(c: { model: string; tool?: string } | { effort: string }) {
  const what = 'model' in c ? c.model : `${effortWord(c.effort)} effort`;
  return {
    title: 'model' in c ? `Switch to ${c.tool ?? what}?` : `Change effort to ${effortWord(c.effort)}?`,
    message: `New conversation on ${what} when idle`,
    confirm: 'model' in c ? 'Switch' : 'Change',
  };
}

/** Whether a change asks first: only a session with a conversation to hand off; one never prompted starts again at once. */
export function asksFirst(d: { session_open: boolean; session_unprompted?: boolean }) {
  return d.session_open && !d.session_unprompted;
}

/** An agent's or a helper's model and effort, in its message box and on its task: a menu changes either, and a model of another tool moves
 * it there. A live session that has had a prompt first asks (a confirm), as it will hand off and start anew; "Apply now" restarts it to
 * take a waiting change at once. */
export function ModelChip({ agent }: { agent: string }) {
  const chip = useRef<HTMLButtonElement>(null);
  const detail = useAgentDetail(agent).data;
  const one = useSetOne(agent);
  const { served } = useServes('setting.set');
  const restart = useServes(VERBS.restart.method).served;
  const run = useVerbRun(agent);
  const options = useAgentOptions(agent);
  if (!detail || options.isLoading) return null;
  const model = detail.settings?.model ?? detail.model;
  const effort = detail.settings?.effort ?? detail.effort;
  const waits =
    (!!detail.settings?.model && detail.settings.model !== detail.model) ||
    (!!detail.settings?.effort && detail.settings.effort !== detail.effort);
  const models = options.data?.tool_models ?? [];
  const tools = options.data?.tools ?? [];
  const own = model ? toolOfModel(models, model) : 'claude';
  const groups = modelGroups({ models, tools, own, model, efforts: EFFORTS });
  const listed = model ? listedModel(models, model) : undefined;
  const word = model ? modelWord(model, listed) : 'Model';
  const title = models.find((m) => m.tool === own)?.tool_title;
  const takes = listed?.efforts ?? EFFORTS;
  const levels = EFFORTS.filter((e) => takes.includes(e));
  const ask = async (words: Parameters<typeof restartWords>[0], change: () => void) => {
    if (!asksFirst(detail)) return change();
    const w = restartWords(words);
    const icon = 'model' in words ? <ArrowLeftRight /> : undefined;
    if (chip.current && (await confirmAt(chip.current, { title: w.title, message: w.message, confirmText: w.confirm, icon }))) change();
  };
  const pickModel = (m: ToolModel) =>
    void ask({ model: modelWord(m.id, m), ...(m.tool === own ? {} : { tool: m.tool_title }) }, () => one.set('model', m.id, { agent }));
  const pickEffort = (e: Effort) => void ask({ effort: e }, () => one.set('effort', e, { agent }));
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
            {restart && detail.session_open && <MenuItem onClick={() => run(VERBS.restart)}>Apply now (restart)</MenuItem>}
          </>
        )}
      </div>
    </Menu>
  );
}
