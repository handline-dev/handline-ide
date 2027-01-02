// The Mac in front of the person: how it is used, and a change of that, which asks first when agents would move.
import { modeAskOf, type MacMode } from '#src/settings/modeWords.ts';
import { activityOf } from '@handline/app-core/shared';
import { unlessTooLate, useData, useModeReads, useNameOf, useRead, useWrite } from '@handline/app-data';
import { useDevices } from '#src/settings/data/devices.ts';
import { sendAgentMoves } from '#src/settings/data/agentMoveSend.ts';
import { useSetOne } from '#src/settings/data/setOne.ts';
import { askModeMoves } from '#src/settings/ModeAsk.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { uuid } from '#src/ui/uuid.ts';

/** `node` is null where this app runs on no Mac of the reader's that can be set. */
export function useThisMac() {
  const { rows } = useDevices();
  const here = rows.find((r) => r.here && r.mine);
  const node = here?.node?.own_tasks ? here.node : null;
  const others = rows.filter((r) => r !== here && r.runner && r.node);
  const solo = others.find((r) => r.mine && r.node?.own_tasks === 'solo')?.name ?? null;
  return {
    node,
    /** None while another of their Macs is on Solo. */
    value: solo ? null : (node?.own_tasks ?? null),
    solo,
    noOther: !others.some((r) => r.mine || r.node?.shared),
  };
}

// One change at a time: a second press while the moves are read asks nothing.
let reading = false;

/** Picks a mode; `anchor` is where its question stands. */
export function usePickMode() {
  const { node, value: now } = useThisMac();
  const { daemon } = useData();
  const reads = useModeReads();
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  const agents = useRead('agents.list', {}).data?.agents ?? [];
  const nameOf = useNameOf();
  const set = useSetOne(node?.id);
  const move = useWrite('agent.device.move', undefined, { inline: true });
  const moveNow = useWrite('agent.device.move_now', undefined, { inline: true });
  const working = (key: string, among = agents) => {
    const agent = among.find((a) => a.key === key);
    return !!agent && activityOf(agent) === 'working';
  };
  const deviceName = (id: string) => nodes.find((n) => n.id === id)?.name ?? 'another device';
  const write = (value: MacMode) => set.setAsync('own_tasks', value, { device: node!.id });

  const read = async (value: MacMode) => {
    const { moves } = await reads.preview(node!.id, value);
    const leaving = value !== 'solo';
    const keys = new Set([...moves.flatMap((m) => (m.to ? [m.agent] : [])), ...(leaving ? (node!.agents?.keys ?? []) : [])]);
    const places = new Map(await Promise.all([...keys].map(async (agent) => [agent, await reads.places(agent)] as const)));
    const stay = (node!.agents?.keys ?? []).filter((key) => places.get(key)?.chosen && places.get(key)?.current === node!.id);
    const ask = modeAskOf({
      moves,
      working: (key) => working(key),
      device: deviceName,
      stay: { names: leaving ? stay.map(nameOf) : [], on: node!.name },
    });
    return { ask, places };
  };

  return async (value: MacMode, anchor: HTMLElement) => {
    if (!node || value === now || reading) return;
    reading = true;
    try {
      const { ask, places } = await read(value);
      if (!ask) return void (await write(value));
      askModeMoves(anchor, ask, async (atOnce) => {
        await write(value);
        // Turns may have begun or ended while the question stood.
        const latest = atOnce ? (await reads.agents()).agents : [];
        void sendAgentMoves({
          daemon,
          targets: ask.moves.map(({ agent, to }) => ({ agent, to, name: nameOf(agent), from: places.get(agent)?.current ?? '' })),
          watch: true,
          send: async (one) => {
            const result = await move.mutateAsync(one);
            if (atOnce && result.action.state === 'running' && working(one.agent, latest))
              void moveNow
                .mutateAsync({ agent: one.agent, request_id: uuid() })
                .catch(unlessTooLate)
                .catch((e: unknown) => toastFailed(`${nameOf(one.agent)} moves when its turn ends`, e));
            return result;
          },
        });
      });
    } catch (e) {
      toastFailed('Not changed', e);
    } finally {
      reading = false;
    }
  };
}
