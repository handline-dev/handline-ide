// An agent's change of model or effort under way, for both apps: what shows meanwhile, whether a pick asks first, and what its bar's
// and its lines' buttons do.
import { activityOf, listedModel, modelWord } from '@handline/app-core/shared';
import { useData } from '#src/data-context.ts';
import { toolName } from '#src/login-need.ts';
import { unlessTooLate } from '#src/place-writes.ts';
import { useAgentDetail, useAgentOptions, useRead } from '#src/read.ts';
import { type SettingSwitch, pickAsks, switchAgain, switchName, switching, switchStepsOf } from '#src/switch-words.ts';
import { usePending, useWrite } from '#src/write.ts';

/** Models and tools by the names the menu writes them with. */
export function useSwitchNames(agent: string) {
  const models = useAgentOptions(agent).data?.tool_models ?? [];
  return {
    model: (id: string) => modelWord(id, listedModel(models, id)),
    tool: (vendor: string) => models.find((m) => m.tool === vendor)?.tool_title ?? toolName(vendor),
  };
}

export function useSettingSwitch(agent: string) {
  const view = useRead('agents.list', {}).data?.agents.find((a) => a.key === agent);
  const detail = useAgentDetail(agent).data;
  const names = useSwitchNames(agent);
  const set = useWrite('setting.set', agent);
  const moveNow = useWrite('agent.move_now', agent);
  const moveCancel = useWrite('agent.move_cancel', agent);
  const dismiss = useWrite('action.dismiss', agent);
  const picked = usePending('setting.set').some((p) => p.agent === agent && (p.key === 'model' || p.key === 'effort'));
  const turn = !!view && activityOf(view) === 'working';
  const now = view?.setting_switch ?? null;
  // A kept account move comes first: Switch now and Cancel would act on it, so the switch offers neither.
  const offered = !view?.pending_move;
  // The pick shows nowhere until it is done: a press just made counts, before the daemon has said it books one.
  const held = switching(view) || (picked && !!detail?.session_open);
  // The view's model and effort are the configured ones; what the session runs is in `running`, `default` where the launch named none.
  const running = view?.running;
  const ran = (key: 'model' | 'effort') => {
    if (!running) return detail?.[key];
    return running[key] === 'default' ? null : running[key];
  };
  return {
    switch: now,
    to: now ? switchName(now, names) : '',
    turn,
    offered,
    held,
    /** The model and effort to show: what runs while a switch waits or runs, else what is set. */
    model: held ? ran('model') : (detail?.settings?.model ?? detail?.model),
    effort: held ? ran('effort') : (detail?.settings?.effort ?? detail?.effort),
    /** What waits for no turn's end and comes with the next start (a changed default, an update). */
    next: {
      model: running?.switches.model === 'next_start' ? (view?.model ?? undefined) : undefined,
      effort: running?.switches.effort === 'next_start' ? (view?.effort ?? undefined) : undefined,
    },
    asks: !!detail && pickAsks({ ...detail, turn }),
    names,
    now: (requestId: string) => moveNow.mutateAsync({ agent, request_id: requestId }).catch(unlessTooLate),
    nowBusy: moveNow.isPending,
    cancel: (requestId: string) => moveCancel.mutateAsync({ agent, request_id: requestId }).catch(unlessTooLate),
    cancelBusy: moveCancel.isPending,
    again: (failed: SettingSwitch) => switchAgain(failed).forEach((w) => set.mutate({ ...w, agent })),
    dismiss: (action: number) => dismiss.mutate({ action }),
    dismissBusy: dismiss.isPending,
  };
}

const seenSteps = new Map<string, string[]>();

/** The steps of a switch under way. A past step is listed only when this app saw it, as a device move's are. */
export function useSwitchSteps(agent: string, now: SettingSwitch | null, to: string) {
  const { daemon } = useData();
  if (!now) return [];
  const key = `${daemon}:${agent}:${now.since}`;
  const seen = seenSteps.get(key) ?? [];
  if (!seen.includes(now.step)) seenSteps.set(key, [...seen, now.step]);
  return switchStepsOf({ step: now.step, to, seen: seenSteps.get(key) ?? [] });
}
