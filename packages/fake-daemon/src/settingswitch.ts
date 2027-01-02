// A model or effort changed under a running session (AgentView.setting_switch): it waits for the turn, agent.move_now stops the turn
// and agent.move_cancel puts the earlier one back. The later steps and a failed switch are a seed's or a test's to set on the view.

import { refused } from '#src/errors.ts';
import type { ModuleHost } from '#src/modules.ts';
import { type Session, view } from '#src/session.ts';

type Before = { settings: Session['settings']; model: string };
const before = new WeakMap<Session, Before>();

const waiting = (s: Session) => s.fx.view?.setting_switch?.step === 'waiting';

/** The session as it ran before this change, read ahead of the write. */
export const ranAs = (s: Session): Before => (waiting(s) && before.get(s)) || { settings: s.settings, model: s.fx.model };

/** Books the switch once model or effort is written under a running session; set back to what it runs, there is none. */
export function noteSwitch(s: Session, was: Before): void {
  if (s.state !== 'running') return;
  const { model, effort, vendor } = s.settings;
  const target = {
    ...(model !== was.settings.model && { model: model || 'default' }),
    ...(effort !== was.settings.effort && { effort: effort || 'default' }),
    ...(vendor !== was.settings.vendor && { tool: vendor ?? 'claude' }),
  };
  if (!Object.keys(target).length) {
    s.fx.view = { ...s.fx.view, setting_switch: null };
    return;
  }
  before.set(s, was);
  const since = s.fx.view?.setting_switch?.since ?? new Date().toISOString();
  s.fx.view = { ...s.fx.view, setting_switch: { step: 'waiting', since, ...target } };
}

/** agent.move_now on a switch: false when the agent has none. */
export function switchNow(s: Session): boolean {
  const now = s.fx.view?.setting_switch;
  if (!now || now.step === 'failed') return false;
  if (now.step === 'waiting') s.fx.view = { ...s.fx.view, setting_switch: { ...now, step: 'stopping' } };
  return true;
}

/** agent.move_cancel on a switch: false when the agent has none; too late past waiting. */
export function cancelSwitch(s: Session): boolean {
  const now = s.fx.view?.setting_switch;
  if (!now || now.step === 'failed') return false;
  if (now.step !== 'waiting') throw refused({ gate: 'state', reason: `too late: <@${s.fx.name}> is already switching` });
  const was = before.get(s);
  if (was) {
    s.settings = was.settings;
    s.fx.model = was.model;
  }
  s.fx.view = { ...s.fx.view, setting_switch: null };
  return true;
}

/** action.dismiss of a failed switch, its agent told again. */
export function dismissSwitch(d: ModuleHost, action: number): boolean {
  const s = [...d.sessions.values()].find((each) => each.fx.view?.setting_switch?.action === action);
  if (!s) return false;
  s.fx.view = { ...s.fx.view, setting_switch: null };
  d.emit('agents', 'agent.changed', { agent: s.fx.name, data: view(s, d.tasks) as unknown as Record<string, unknown> });
  return true;
}
