import { effortWord } from '@handline/app-core/shared';
import { VERBS } from '@handline/app-core/chat';
import { EFFORTS, useAgentDetail, useAgentOptions, useServes, useVerbRun } from '@handline/app-data';
import { ChevronDown } from 'lucide-react';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { confirm } from '#src/ui/modal.tsx';
import { MenuHeading, MenuRule } from '#src/chat/agent/menuParts.tsx';
import { useSetOne } from '#src/settings/data/setOne.ts';

type Change = { model?: string; effort?: string };

/** The confirm's words for a change of model, effort or both: a live session takes it at its next idle moment by writing a handoff note
 *  and starting a new conversation on it. */
export function restartWords(c: Change) {
  const effort = effortWord(c.effort ?? '');
  const what = c.model && effort ? `${c.model} at ${effort} effort` : (c.model ?? `${effort} effort`);
  return {
    title: c.model ? `Switch to ${what}?` : `Change effort to ${effort}?`,
    message: `New conversation on ${what} when idle`,
    confirm: c.model ? 'Switch' : 'Change',
  };
}

/** Whether a change asks first: only a session with a conversation to hand off; one never prompted starts again at once. */
export function asksFirst(d: { session_open: boolean; session_unprompted?: boolean }) {
  return d.session_open && !d.session_unprompted;
}

/** The agent's model and effort, in the message box: a menu changes either. A live session that has had a prompt first asks (a confirm),
 * as it will hand off and start anew; "Apply now" restarts it to take a waiting change at once. */
export function ModelChip({ agent }: { agent: string }) {
  const detail = useAgentDetail(agent).data;
  const one = useSetOne(agent);
  const { served } = useServes('setting.set');
  const restart = useServes(VERBS.restart.method).served;
  const run = useVerbRun(agent);
  const options = useAgentOptions().data;
  if (!detail) return null;
  const model = detail.settings?.model ?? detail.model;
  const effort = detail.settings?.effort ?? detail.effort;
  const waits =
    (!!detail.settings?.model && detail.settings.model !== detail.model) ||
    (!!detail.settings?.effort && detail.settings.effort !== detail.effort);
  const models = [...new Set([...(options?.models ?? []), ...(model ? [model] : [])])];
  const versions: Record<string, string> = options?.model_versions ?? {};
  const change = (values: { model?: string; effort?: (typeof EFFORTS)[number] }) => {
    if (values.model !== undefined) one.set('model', values.model, { agent });
    if (values.effort !== undefined) one.set('effort', values.effort, { agent });
  };
  const pick = async (values: { model?: string; effort?: (typeof EFFORTS)[number] }) => {
    if (!asksFirst(detail)) return change(values);
    const w = restartWords(values);
    if (await confirm({ title: w.title, message: w.message, confirmText: w.confirm })) change(values);
  };
  return (
    <Menu
      trigger={
        <button
          type="button"
          disabled={!served}
          title={waits ? 'From its next start' : 'Model and effort'}
          className="flex h-7 items-center gap-1 rounded-md px-2 text-xs text-muted outline-none hover:bg-hover/30 hover:text-fg focus-visible:ring-2 focus-visible:ring-accent data-[popup-open]:text-fg"
        >
          {model ?? 'Model'}
          {effort && <span>· {effortWord(effort)}</span>}
          {waits && <span className="size-1.5 rounded-full bg-warning" aria-label="from its next start" />}
          <ChevronDown size={12} />
        </button>
      }
    >
      <MenuHeading>Model</MenuHeading>
      {models.map((m) => (
        <MenuItem key={m} checked={m === model} onClick={() => m !== model && void pick({ model: m })}>
          {m}
          {versions[m] && <span className="text-muted"> {versions[m]}</span>}
        </MenuItem>
      ))}
      <MenuRule />
      <MenuHeading>Effort</MenuHeading>
      {EFFORTS.map((e) => (
        <MenuItem key={e} checked={e === effort} onClick={() => e !== effort && void pick({ effort: e })}>
          {effortWord(e)}
        </MenuItem>
      ))}
      {waits && (
        <>
          <MenuRule />
          <MenuHeading>From its next start</MenuHeading>
          {restart && detail.session_open && <MenuItem onClick={() => run(VERBS.restart)}>Apply now (restart)</MenuItem>}
        </>
      )}
    </Menu>
  );
}
