// A task's move is on its way for every view of the task from the press, not only for the view that sent it.
import type { AgentView, TaskDetail } from '@handline/client';
import { act, Fragment } from 'react';
import { afterEach, expect, it } from 'vitest';
import {
  useAgentDevice,
  useAgentDevicePick,
  useAgentPlace,
  useHelperStart,
  useMoveAccounts,
  useStartNow,
  useTaskPlace,
} from '#src/index.ts';
import { mount, openStore, probe, refuse, sleep, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

const node = (id: string, name: string) => ({ id, name, online: true, self: id === 'main', person: 'me' });
const task = (id: number) => ({ id, state: 'doing', device: 'main', to: 'a1' }) as unknown as TaskDetail;

it('is moving in the view that did not press, while the daemon has not answered, and not for another task', async () => {
  let answer = (_: unknown) => {};
  const c = stubClient((m) => {
    if (m === 'node.status') return { nodes: [node('main', 'mac'), node('mini', 'Mac mini')] };
    if (m === 'people.list') return { people: [] };
    if (m === 'agents.list') return { agents: [], cursor: 1 };
    if (m === 'task.places') return { can_move: true, shared: null, places: [{ node: 'mini', shared: false, logged_in: true }] };
    if (m === 'task.move') return new Promise((r) => (answer = r));
    return {};
  });
  const row = probe(() => useTaskPlace(task(7))?.runOn);
  const sheet = probe(() => useTaskPlace(task(7))?.runOn);
  const other = probe(() => useTaskPlace(task(8))?.runOn);
  const views = (
    <>
      {row.node}
      {sheet.node}
      {other.node}
    </>
  );
  await mount(openStore(c), views);
  await until(() => sheet.get()?.own.length, 'the choices');
  await act(async () => sheet.get()?.move('mini'));
  await until(() => row.get()?.moving, 'the move in the other view');
  expect(c.count('task.move')).toBe(1);
  expect([sheet.get()?.moving, other.get()?.moving]).toEqual([true, false]);
  await act(async () => answer({ action: { id: 1, kind: 'task_move', state: 'done' } }));
  await until(() => row.get()?.moving === false, 'the end of the press');
});

it('says edits come along when possible only from started work on a device that is reached', async () => {
  const c = stubClient((m) => {
    if (m === 'node.status') return { nodes: [node('main', 'mac'), { ...node('mini', 'Mac mini'), online: false }] };
    if (m === 'people.list') return { people: [] };
    if (m === 'agents.list') return { agents: [], cursor: 1 };
    if (m === 'task.places') return { can_move: true, shared: null, places: [] };
    return {};
  });
  const edits = (t: Partial<TaskDetail>) => probe(() => useTaskPlace({ ...task(7), ...t })?.runOn.edits);
  const views = [edits({}), edits({ device: 'mini' }), edits({ state: 'queued' })];
  await mount(
    openStore(c),
    <>
      {views[0].node}
      {views[1].node}
      {views[2].node}
    </>,
  );
  await until(() => views[0].get(), 'the note');
  expect(views.map((v) => v.get())).toEqual([
    'Edits not committed come along when possible. The rest stay on mac.',
    'Edits not committed stay on Mac mini.',
    'Edits not committed stay on mac.',
  ]);
});

it('sends a waiting task that has no device from an empty one', async () => {
  const c = stubClient((m) => {
    if (m === 'node.status') return { nodes: [node('mini', 'Mac mini')] };
    if (m === 'people.list') return { people: [] };
    if (m === 'agents.list') return { agents: [], cursor: 1 };
    if (m === 'task.places')
      return {
        can_move: true,
        wait_reason: 'Mac mini is at its CPU limit',
        shared: null,
        places: [{ node: 'mini', shared: true, logged_in: true, unavailable_reason: null }],
      };
    if (m === 'task.move') return { action: { id: 1, kind: 'task_move', state: 'running' } };
    return {};
  });
  const waiting = { id: 9, state: 'queued', device: null, to: 'a1', blockers: [] } as unknown as TaskDetail;
  const start = probe(() => useStartNow(waiting));
  await mount(openStore(c), start.node);
  await until(() => start.get(), 'Start now');
  await act(async () => start.get()?.start('mini'));
  await until(() => c.count('task.move'), 'the send');
  expect(c.calls.find((x) => x.method === 'task.move')?.params).toMatchObject({ task: 9, from: '', to: 'mini' });
});

it("tells a task no device starts as its agent's own to start", async () => {
  const c = stubClient((m) => {
    if (m === 'node.status') return { nodes: [node('mini', 'Mac mini')] };
    if (m === 'people.list') return { people: [] };
    if (m === 'agents.list') return { agents: [{ key: 'a1', name: 'lead', status: { reason: 'devices_standby', tasks: [9] } }], cursor: 1 };
    if (m === 'task.places')
      return {
        can_move: true,
        wait_reason: 'no device starts your tasks by itself',
        shared: null,
        places: [{ node: 'mini', shared: true, logged_in: true, unavailable_reason: null }],
      };
    return {};
  });
  const waiting = (id: number) => ({ id, state: 'queued', device: null, to: 'a1', blockers: [] }) as unknown as TaskDetail;
  const current = probe(() => useStartNow(waiting(9))?.foot);
  const next = probe(() => useStartNow(waiting(10))?.foot);
  await mount(
    openStore(c),
    <>
      {current.node}
      {next.node}
    </>,
  );
  await until(() => current.get() && next.get(), 'Start now');
  expect(current.get()).toBe('Starts there now, even at its CPU limit.');
  expect(next.get()).toBe('A helper starts it there now. lead keeps its own task.');
});

it('names on the chip the device Automatic means, for work that has not started, and a picked device as it is', async () => {
  const places = (chosen: boolean) => ({ current: 'mini', automatic: 'main', chosen, can_move: true, edits_may_stay: false, places: [] });
  const c = stubClient((m, p) => {
    if (m === 'node.status') return { nodes: [node('main', 'mac'), node('mini', 'Mac mini')] };
    if (m === 'people.list') return { people: [] };
    if (m === 'agents.list') return { agents: [], cursor: 1 };
    if (m === 'agent.places') return places((p as { agent: string }).agent === 'picked');
    return {};
  });
  const automatic = probe(() => useAgentDevicePick('idle')?.name);
  const picked = probe(() => useAgentDevicePick('picked')?.name);
  await mount(
    openStore(c),
    <>
      {automatic.node}
      {picked.node}
    </>,
  );
  await until(() => automatic.get() && picked.get(), 'both chips');
  expect([automatic.get(), picked.get()]).toEqual(['mac', 'Mac mini']);
});

it('moves an agent for another device, and for Automatic only work that is on a device that is offline', async () => {
  const at = { current: 'mini', automatic: 'main', chosen: false, can_move: true, edits_may_stay: false, places: [] };
  const places: Record<string, object> = {
    online: { ...at, current: 'main', chosen: true, edits_may_stay: true },
    idle: at,
    picked: { ...at, chosen: true },
    begun: at,
    edits: { ...at, edits_may_stay: true },
  };
  const c = stubClient((m, p) => {
    if (m === 'node.status') return { nodes: [node('main', 'mac'), { ...node('mini', 'Mac mini'), online: false }] };
    if (m === 'people.list') return { people: [] };
    if (m === 'agents.list') return { agents: [{ key: 'begun', name: 'begun', task: { id: 7, title: '' } }], cursor: 1 };
    if (m === 'agent.places') return places[(p as { agent: string }).agent];
    return {};
  });
  const views = Object.keys(places).map((agent) =>
    probe(() => {
      const pick = useAgentDevicePick(agent);
      const automatic = pick?.choices.shared.find((x) => x.to === 'automatic');
      return pick && [...['main', 'mini', 'automatic'].map(pick.moves), !!automatic?.current];
    }),
  );
  await mount(
    openStore(c),
    views.map((v, i) => <Fragment key={i}>{v.node}</Fragment>),
  );
  await until(() => views.every((v) => v.get()) && views[3].get()?.[2], 'the picks');
  expect(Object.fromEntries(Object.keys(places).map((agent, i) => [agent, views[i].get()]))).toEqual({
    online: [false, true, false, false],
    idle: [true, false, false, true],
    picked: [true, false, false, false],
    begun: [true, false, true, true],
    edits: [true, false, true, true],
  });
});

it("says a helper's limit or offline device over a failed start, and any other failure as it is", async () => {
  const failed = {
    id: 1,
    kind: 'task_move',
    state: 'failed',
    stage: 'wait',
    target: 'mini',
    said: 'It is on the landing seat.',
    started_at: 0,
  };
  const causes = [
    { kind: 'usage_wall', account: 'alpha' },
    { kind: 'device_offline', device: 'mini' },
    { kind: 'cpu_limit', device: 'mini' },
  ];
  const c = stubClient((m, p) => {
    if (m === 'node.status') return { nodes: [node('main', 'mac'), node('mini', 'Mac mini')] };
    if (m === 'people.list') return { people: [] };
    if (m === 'agents.list') return { agents: [], cursor: 1 };
    if (m === 'accounts.list') return { accounts: [{ name: 'alpha', label: 'alpha', vendor: 'claude' }] };
    if (m === 'task.get') {
      const { task: id } = p as { task: number };
      return { id, state: 'queued', device: null, to: 'h', blockers: [], waiting: { cause: causes[id] }, last_action: failed };
    }
    return {};
  });
  const starts = causes.map((_, id) =>
    probe(() => useHelperStart({ key: 'h', hired_from: 'a1', task: { id, title: '' } } as unknown as AgentView).start),
  );
  await mount(
    openStore(c),
    <>
      {starts.map((p, i) => (
        <div key={i}>{p.node}</div>
      ))}
    </>,
  );
  const words = () =>
    starts.map((p) => {
      const at = p.get();
      return at?.kind === 'waiting' ? at.by?.says : at?.kind === 'failed' && `${at.device}: ${at.why}`;
    });
  const all = ['alpha is at its limit', 'Mac mini is offline', 'Mac mini: It is on the landing seat'];
  await until(() => words().join() === all.join(), 'the names');
});

it('says a start is under way from the press on in a team of one device', async () => {
  const c = stubClient((m) => {
    if (m === 'node.status') return { nodes: [node('main', 'mac')] };
    if (m === 'people.list') return { people: [] };
    if (m === 'agents.list') return { agents: [{ key: 'a1', name: 'lead', status: { reason: 'devices_busy', tasks: [9] } }], cursor: 1 };
    if (m === 'task.get') return { id: 9, state: 'queued', device: null, to: 'a1', blockers: [] };
    if (m === 'task.places')
      return {
        can_move: true,
        wait_reason: 'mac is at its CPU limit',
        shared: null,
        places: [{ node: 'main', shared: true, logged_in: true }],
      };
    if (m === 'task.move') return new Promise(() => {});
    return {};
  });
  const waiting = { id: 9, state: 'queued', device: null, to: 'a1', blockers: [] } as unknown as TaskDetail;
  const start = probe(() => useStartNow(waiting));
  const at = probe(() => useAgentPlace('a1').at?.place);
  await mount(
    openStore(c),
    <>
      {start.node}
      {at.node}
    </>,
  );
  await until(() => start.get(), 'Start now');
  expect(at.get()).toBeUndefined();
  await act(async () => start.get()?.start('main'));
  await until(() => at.get()?.state?.kind === 'starting', 'the start');
  expect(at.get()?.device).toBe('mac');
});

it('says Automatic off a lost device is moving only when edits may stay there', async () => {
  const c = stubClient((m, p) => {
    if (m === 'node.status') return { nodes: [node('main', 'mac'), { ...node('mini', 'Mac mini'), online: false }] };
    if (m === 'people.list') return { people: [] };
    if (m === 'agents.list') return { agents: [], cursor: 1 };
    if (m === 'agent.places') {
      const edits = (p as { agent: string }).agent === 'edited';
      return { current: 'mini', automatic: 'main', chosen: true, can_move: true, edits_may_stay: edits, places: [] };
    }
    if (m === 'agent.device.move') return new Promise(() => {});
    return {};
  });
  const idle = probe(() => useAgentDevicePick('idle'));
  const edited = probe(() => useAgentDevicePick('edited'));
  await mount(
    openStore(c),
    <>
      {idle.node}
      {edited.node}
    </>,
  );
  await until(() => idle.get() && edited.get(), 'both picks');
  await act(async () => {
    idle.get()?.move('automatic');
    edited.get()?.move('automatic');
  });
  await until(() => idle.get()?.retrying && edited.get()?.retrying, 'the presses');
  expect([idle.get()?.deviceMove, edited.get()?.deviceMove?.kind]).toEqual([null, 'moving']);
});

it('marks the accounts of an agent with no task by the logins of the device picked for it', async () => {
  const account = (name: string, machines: string[]) => ({ name, label: name, vendor: 'claude', machines, login_state: 'ok', agents: [] });
  const c = stubClient((m) => {
    if (m === 'node.status') return { nodes: [node('main', 'mac'), node('mini', 'Mac mini')] };
    if (m === 'people.list') return { people: [] };
    if (m === 'agents.list') return { agents: [{ key: 'a1', name: 'idle', workspace: 'w' }], cursor: 1 };
    if (m === 'workspaces.list') return { workspaces: [{ key: 'w', machine: 'main' }] };
    if (m === 'accounts.list') return { accounts: [account('there', ['mini']), account('here', [])] };
    if (m === 'agent.places')
      return { current: 'mini', automatic: 'mini', chosen: true, can_move: true, edits_may_stay: false, places: [] };
    return {};
  });
  const move = probe(() => {
    const { device, listed, missing } = useMoveAccounts('a1', '');
    return device && listed.length ? { device: device.id, missing: listed.filter(missing).map((a) => a.name) } : undefined;
  });
  await mount(openStore(c), move.node);
  await until(() => move.get()?.device === 'mini', 'the picked device');
  expect(move.get()?.missing).toEqual(['here']);
});

it("answers no device while the pick is being read, and the workspace's when that read fails", async () => {
  let fail = (): void => undefined;
  const read = new Promise((_, reject) => (fail = () => reject(refuse())));
  const c = stubClient((m) => {
    if (m === 'node.status') return { nodes: [node('main', 'mac'), node('mini', 'Mac mini')] };
    if (m === 'people.list') return { people: [] };
    if (m === 'agents.list') return { agents: [{ key: 'a1', name: 'idle', workspace: 'w' }], cursor: 1 };
    if (m === 'workspaces.list') return { workspaces: [{ key: 'w', machine: 'main' }] };
    if (m === 'agent.places') return read;
    return {};
  });
  const device = probe(() => useAgentDevice('a1')?.id);
  await mount(openStore(c), device.node);
  await until(() => c.count('agent.places') && c.count('node.status') && c.count('workspaces.list'), 'the reads');
  await sleep(20);
  expect(device.get()).toBeUndefined();
  await act(async () => fail());
  await until(() => device.get() === 'main', "the workspace's device");
});
