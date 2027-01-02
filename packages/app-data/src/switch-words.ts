// A change of model, effort or tool under a running session (AgentView.setting_switch): the words the Mac and the phone share.
import type { AgentView } from '@handline/client';
import { effortLabel } from '@handline/app-core/shared';

export type SettingSwitch = NonNullable<AgentView['setting_switch']>;

/** A model's name as the menu writes it, and a tool's. */
export type SwitchNames = { model: (id: string) => string; tool: (vendor: string) => string };

/** What a change goes to; `default` is none picked. */
export type SwitchTarget = Pick<SettingSwitch, 'model' | 'effort' | 'tool'>;

/** What is switched to: `opus 5.5`, `Max effort`, `Codex, GPT-5.6-Sol`. */
export function switchName(to: SwitchTarget, names: SwitchNames): string {
  const model = to.model && (to.model === 'default' ? 'the default model' : names.model(to.model));
  const effort = to.effort && (to.effort === 'default' ? 'the default effort' : `${effortLabel(to.effort)} effort`);
  return [to.tool && names.tool(to.tool), model, effort].filter(Boolean).join(', ');
}

/** Whether the switch waits or runs: until it ends, what shows is what the agent runs now. */
export const switching = (a: Pick<AgentView, 'setting_switch'> | undefined): boolean =>
  !!a?.setting_switch && a.setting_switch.step !== 'failed';

/** Whether a pick asks before it is made: with no turn under way and a conversation to hand off. During a turn it waits for the end
 *  by itself, and a session never prompted starts again at once. */
export const pickAsks = (o: { session_open: boolean; session_unprompted?: boolean; turn: boolean }): boolean =>
  !o.turn && o.session_open && !o.session_unprompted;

/** The question before a switch goes now. */
export function switchConfirmOf(o: { agent: string; to: string; turn: boolean }) {
  const first = o.turn ? 'stops its turn, writes' : 'writes';
  return {
    title: `Switch to ${o.to} now?`,
    // eslint-disable-next-line handline/copy -- the agreed words
    message: `${o.agent} ${first} a handoff and starts a new conversation on ${o.to}.`,
    confirmText: 'Switch now',
  };
}

/** The writes that ask for a failed switch again. */
export type SwitchWrite = { key: 'model' | 'effort'; value?: string; reset?: true };
export const switchAgain = (s: SettingSwitch): SwitchWrite[] =>
  (['model', 'effort'] as const).flatMap((key): SwitchWrite[] => {
    const value = s[key];
    if (!value) return [];
    return [value === 'default' ? { key, reset: true } : { key, value }];
  });

const SWITCH_STEPS = ['stopping', 'handoff', 'starting'] as const;
const SWITCH_STAGE = { stopping: 'stopping its turn', handoff: 'writing its handoff', starting: 'starting again' };

/** The step under way, 0 to 2 of SWITCH_STEPS and its words; null while it waits (a step not known waits too) and once it failed. */
function switchStage(step: string): { at: number; says: string } | null {
  const at = SWITCH_STEPS.findIndex((x) => x === step);
  const name = SWITCH_STEPS[at];
  return name ? { at, says: SWITCH_STAGE[name] } : null;
}

export type SwitchStep = { step: (typeof SWITCH_STEPS)[number]; words: string; state: 'over' | 'now' | 'next' };

/** The steps of a switch under way. `seen` are the steps this screen saw: a past one it never saw was passed over and is left out. */
export function switchStepsOf(o: { step: string; to: string; seen: readonly string[] }): SwitchStep[] {
  const stage = switchStage(o.step);
  if (!stage) return [];
  const words = { stopping: 'Stop its turn', handoff: 'Write its handoff', starting: `Start on ${o.to}` };
  return SWITCH_STEPS.flatMap((step, i) => {
    if (i < stage.at && !o.seen.includes(step)) return [];
    return [{ step, words: words[step], state: i < stage.at ? 'over' : i === stage.at ? 'now' : 'next' } as const];
  });
}

/** The switch as its bar says it: what it goes to, and the step under way. app-core's agentBarOf takes it in its context. */
export function switchSaid(now: AgentView['setting_switch'], names: SwitchNames) {
  if (!now) return null;
  const stage = switchStage(now.step);
  return { to: switchName(now, names), says: stage?.says ?? null, step: stage?.at ?? null, steps: stage ? SWITCH_STEPS.length : 0 };
}
