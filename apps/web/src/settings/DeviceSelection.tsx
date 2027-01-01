import { useMe } from '@handline/app-react';
import { activityOf } from '@handline/app-core/shared';
import { useData, useDeviceAgentPlaces, usePending, useRead, useWrite } from '@handline/app-data';
import { ArrowRightLeft, ChevronDown } from 'lucide-react';
import { useState } from 'react';
import { deviceSelectionChoices, selectableAgents } from '#src/settings/data/deviceSelection.ts';
import { beginAgentMoveBatch, finishAgentMove, settleAgentSend, trackAgentMove } from '#src/settings/data/agentMoveBatches.ts';
import { DeviceMenu } from '#src/tools/RunsOn.tsx';
import { Button } from '#src/ui/Button.tsx';
import { failureOf } from '#src/ui/toastFailed.ts';
import { toast } from '#src/ui/toast.tsx';

// eslint-disable-next-line handline/copy -- the agreed menu note
const DEVICE_PICK_NOTE = 'A device you pick stays until you change it.';

export function useDeviceSelection(keys: readonly string[], current: string, nameOf: (key: string) => string) {
  const [selecting, setSelecting] = useState(false);
  const [selected, setSelected] = useState<Set<string>>(() => new Set());
  const { daemon } = useData();
  const { places, refresh } = useDeviceAgentPlaces(keys);
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  const agents = useRead('agents.list', {}).data?.agents ?? [];
  const me = useMe();
  const pending = usePending('agent.device.move');
  const write = useWrite('agent.device.move', undefined, { inline: true });
  const eligible = selectableAgents(keys, places);
  const picked = eligible.filter((key) => selected.has(key));
  const choices = deviceSelectionChoices({ selected: picked, places, nodes, me, current });
  const done = () => {
    setSelecting(false);
    setSelected(new Set());
  };
  const toggle = (keys: string[]) =>
    setSelected((before) => {
      const next = new Set(before);
      const remove = keys.every((key) => next.has(key));
      for (const key of keys)
        if (eligible.includes(key)) {
          if (remove) next.delete(key);
          else next.add(key);
        }
      return next;
    });
  const move = async (to: string) => {
    const choice = choices.find((row) => row.choice.to === to);
    if (!choice) return;
    const targets = choice.agents;
    done();
    const batch = to === 'automatic' ? null : beginAgentMoveBatch(daemon, targets.length);
    const results = await Promise.allSettled(
      targets.map(async (agent) => {
        try {
          const result = await write.mutateAsync({ agent, from: places.get(agent)?.current ?? '', to });
          if (batch !== null) {
            if (result.action.state === 'running') trackAgentMove(batch, agent, { name: nameOf(agent), id: result.action.id });
            else if (result.action.state === 'failed') finishAgentMove(batch, agent, { name: nameOf(agent), reason: result.action.said });
          }
          return result;
        } catch (error) {
          if (batch !== null) finishAgentMove(batch, agent, { name: nameOf(agent), reason: failureOf(error).line });
          throw error;
        } finally {
          if (batch !== null) settleAgentSend(batch);
        }
      }),
    );
    const failed = [
      ...results.flatMap((result, index) =>
        result.status === 'rejected'
          ? [`${nameOf(targets[index])}: ${failureOf(result.reason).line}`]
          : result.value.action.state === 'failed'
            ? [`${nameOf(targets[index])}: ${result.value.action.said}`]
            : [],
      ),
    ];
    if (to === 'automatic') {
      if (failed.length)
        toast(`${failed.length} of ${targets.length} did not change: ${failed.join('\n')}`, { tone: 'warning', ms: null }); // copy-ok: batch failure and its details
      else toast(`${targets.length} ${targets.length === 1 ? 'agent' : 'agents'} set to Automatic`);
    }
  };
  const moving = (key: string) => {
    const sent = pending.find((p) => p.agent === key && p.to !== 'automatic');
    const last = places.get(key)?.last_action;
    const target = sent?.to ?? (last?.state === 'running' && last.target !== current ? last.target : undefined);
    if (!target) return null;
    const name = nodes.find((node) => node.id === target)?.name ?? 'another device';
    const agent = agents.find((item) => item.key === key);
    return `Moving to ${name}${(sent || last?.stage === 'wait') && agent && activityOf(agent) === 'working' ? ' · when this turn ends' : ''}`;
  };
  const menu = (
    <DeviceMenu
      label="Run on"
      shared={choices.filter((r) => r.choice.to === 'automatic' || r.choice.shared).map((r) => r.choice)}
      own={choices.filter((r) => r.choice.to !== 'automatic' && !r.choice.shared).map((r) => r.choice)}
      pick={(to) => void move(to)}
      onOpen={refresh}
      side="top"
      foot={DEVICE_PICK_NOTE}
      detail={(to) => choices.find((r) => r.choice.to === to)?.detail ?? null}
      trigger={
        <Button variant="ghost" icon={<ArrowRightLeft />} iconEnd={false}>
          Move to <ChevronDown />
        </Button>
      }
    />
  );
  const selectAll = () => setSelected(new Set(eligible));
  return { selecting, setSelecting, selected, eligible, picked, toggle, selectAll, done, moving, menu };
}

export type DeviceSelection = ReturnType<typeof useDeviceSelection>;

export function SelectionBox({ selection, keys, label }: { selection: DeviceSelection; keys: string[]; label: string }) {
  const eligible = keys.filter((key) => selection.eligible.includes(key));
  if (!selection.selecting) return null;
  if (!eligible.length) return <span aria-hidden className="size-4 shrink-0" />;
  const count = eligible.filter((key) => selection.selected.has(key)).length;
  return (
    <input
      type="checkbox"
      aria-label={`Select ${label}`}
      checked={count === eligible.length}
      ref={(element) => {
        if (element) element.indeterminate = count > 0 && count < eligible.length;
      }}
      onChange={() => selection.toggle(eligible)}
      className="size-4 shrink-0 accent-accent"
    />
  );
}
