// The bar on a task's page: what holds the task, and what gets past it.
import type { TaskDetail } from '@handline/client';
import { afterEach, expect, it } from 'vitest';
import { useAccounts, useRead, useTaskBar } from '#src/index.ts';
import { mount, openStore, probe, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

const node = (id: string, name: string) => ({ id, name, online: id !== 'air', self: id === 'main', person: 'me' });
const limited = { account: 'alpha', since: '', until: null, accounts: ['beta'], other_tools: [], first_reset: null };
const agents = [
  { key: 'a1', name: 'lead' },
  { key: 'a2', name: 'web', limit_wait: limited },
  { key: 'a3', name: 'docs', limit_wait: { ...limited, accounts: [], first_reset: { account: 'beta', until: null } } },
];
const accounts = ['alpha', 'beta'].map((name) => ({ name, label: name, vendor: 'claude' }));

async function barsOf(
  tasks: Record<string, { task: Partial<TaskDetail>; cause?: object }>,
  nodes = [node('main', 'mac'), node('air', 'Air')],
) {
  const all = Object.values(tasks).map(({ task, cause }, i) => ({
    task: { id: i + 1, state: 'doing', device: 'main', to: 'a1', blockers: [], ...task } as unknown as TaskDetail,
    cause,
  }));
  const c = stubClient((m, p) => {
    if (m === 'node.status') return { nodes };
    if (m === 'people.list') return { people: [] };
    if (m === 'agents.list') return { agents, cursor: 1 };
    if (m === 'accounts.list') return { accounts };
    if (m === 'task.places') return { can_move: true, shared: null, places: [], wait_cause: all[(p as { task: number }).task - 1].cause };
    return {};
  });
  // The names a bar says come with these.
  const names = probe(() => {
    const nodeRead = useRead('node.status', {});
    const agentRead = useRead('agents.list', {});
    const accountRead = useAccounts();
    return !!nodeRead.data && !!agentRead.data && !!accountRead.data;
  });
  const probes = all.map(({ task }) => probe(() => useTaskBar(task)));
  await mount(
    openStore(c),
    <>
      {names.node}
      {probes.map((p, i) => (
        <div key={i}>{p.node}</div>
      ))}
    </>,
  );
  await until(() => names.get() && probes.every((p) => p.get()?.bar || p.get()?.behind), 'every bar');
  return probes.map((p) => {
    const { bar, behind } = p.get();
    return bar ? [[bar.says, bar.reason].filter(Boolean).join(' · '), bar.act] : behind;
  });
}

const queued = (cause: object) =>
  ({ state: 'queued', device: null, waiting: { on: 'full', text: '', tasks: [], since: '', cause } }) as never;

it('says what holds a task and what gets past it', async () => {
  const said = await barsOf({
    offline: { task: { device: 'air' } },
    // A begun task has its cause only among its places.
    begunBusy: { task: {}, cause: { kind: 'cpu_limit', device: 'main' } },
    busy: { task: queued({ kind: 'cpu_limit', device: 'main' }) },
    everyDevice: { task: queued({ kind: 'devices_busy' }) },
    waitsForAir: { task: queued({ kind: 'device_offline', device: 'air' }) },
    behind: { task: queued({ kind: 'behind_task', task: 44 }) },
    room: { task: { to: 'a2' }, cause: { kind: 'usage_wall', account: 'alpha' } },
    noRoom: { task: { to: 'a3' }, cause: { kind: 'usage_wall', account: 'alpha' } },
  });
  expect(said).toEqual([
    ['Air is offline', 'device'],
    ['mac is busy', 'force'],
    ['mac is busy', 'start'],
    ['Every device is busy', 'start'],
    ['Air is offline', 'start'],
    44,
    ['alpha is at its limit', 'account'],
    ['Every Claude account is at its limit', 'accounts'],
  ]);
});

const unsent = (cause: object): Partial<TaskDetail> => ({
  ...(queued(cause) as object),
  last_action: {
    id: 1,
    kind: 'task_move',
    state: 'failed',
    stage: 'wait',
    target: 'main',
    said: 'It is on the landing seat.',
    started_at: 0,
  },
});

it('says a start that failed, or the limit or offline device another start would fail on', async () => {
  const sent = {
    busy: { task: unsent({ kind: 'cpu_limit', device: 'main' }) },
    behind: { task: unsent({ kind: 'behind_task', task: 44 }) },
    offline: { task: unsent({ kind: 'device_offline', device: 'air' }) },
    limit: { task: { ...unsent({ kind: 'usage_wall', account: 'alpha' }), to: 'a3' } },
  };
  const failure = ['Did not start on mac · It is on the landing seat', 'start'];
  expect(await barsOf(sent)).toEqual([failure, failure, ['Air is offline', 'start'], ['Every Claude account is at its limit', 'accounts']]);
});

it('says a start that failed in a team of one device', async () => {
  const said = await barsOf({ one: { task: unsent({ kind: 'behind_task', task: 44 }) } }, [node('main', 'mac')]);
  expect(said).toEqual([['Did not start on mac · It is on the landing seat', 'start']]);
});

it('says an account at its limit in a team of one device', async () => {
  const said = await barsOf({ one: { task: { to: 'a2' }, cause: { kind: 'usage_wall', account: 'alpha' } } }, [node('main', 'mac')]);
  expect(said).toEqual([['alpha is at its limit', 'account']]);
});
