import { randomUUID } from 'node:crypto';
import { devices as baseDevices, people, setup, moveBoard, checkMovedDoor } from '../bench/setup.mjs';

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
  });
  const wake = await step('The first Mini sleeps.', () => mini.fault.sleep());
  try {
    await step.notBuilt('The second Mini takes the board and the task continues.', 'shared board takeover', async () => {
      await expect.board(second, 'Mini2', { slept: !!wake });
      context.board('Mini2');
      await expect.task(owner, task).state('doing');
    });
  } finally { await step('The first Mini wakes.', wake); }
  await step.notBuilt('Both laptops see one board after the first Mini wakes.', 'shared board takeover', async () => {
    await Promise.all([expect.board(owner, 'Mini2'), expect.board(member, 'Mini2')]);
  });
}
