import { randomUUID } from 'node:crypto';
import { devices as baseDevices, people, setup, moveBoard, checkMovedDoor } from '../bench/setup.mjs';
import { until } from '../bench/wait.mjs';

export { people };
export const devices = [...baseDevices, { name: 'Mini2', person: 'ana', share: ['ana', 'ben'], network: 'lan' }];

export async function run(context) {
  const { step, device, expect } = context;
  const { owner, member, mini } = await setup(context, { miniNames: ['Mini', 'Mini2'] });
  const second = device('Mini2');
  const move = await step('The first Mini becomes the main computer.', () => moveBoard(context, owner, mini));
  await step.diagnostic('AnaLaptop reaches the main computer on its own door.', () => checkMovedDoor(owner, mini, move));
  let task;
  await step('Ana assigns a task before the main computer sleeps.', async () => {
    task = (await owner.rpc('task.new', { owner: 'bench-ana', title: 'Keep working during sleep', body: 'Work on the task.', time_box: '1h', request_id: randomUUID() })).task;
    await expect.task(owner, task).state('doing');
    const node = await second.node();
    const afterFlush = Date.now() + 60_000; // the board copy can be one minute behind
    await until('Mini2 has a board copy after the task began', 150_000, async () => {
      const copy = (await owner.rpc('node.status')).nodes.find((entry) => entry.id === node)?.copy;
      return copy && Date.parse(copy.matched_at) >= afterFlush;
    });
  });
  const wake = await step('The first Mini sleeps.', () => mini.fault.sleep());
  try {
    await step('The second Mini takes the board and the task continues.', async () => {
      const node = await second.node();
      await until('Mini2 takes over the board', 210_000, async () => (await second.rpc('node.status')).master?.id === node);
      context.board('Mini2');
      await expect.task(owner, task).state('doing');
    });
  } finally { await step('The first Mini wakes.', wake); }
  await step('The first Mini rejoins the new main computer.', async () => {
    const former = await mini.node();
    const current = await second.node();
    await until('the former main rejoins as a runner', 120_000, async () => {
      const status = await second.rpc('node.status');
      return status.master?.id === current && status.nodes.some((node) => node.id === former && node.online) && (await mini.rpc('node.status')).master?.id === current;
    });
  });
  await step('Both laptops see one board after the first Mini wakes.', async () => {
    await Promise.all([expect.board(owner, 'Mini2'), expect.board(member, 'Mini2')]);
  });
}

