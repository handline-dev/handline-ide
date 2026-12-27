import { randomUUID } from 'node:crypto';
import { devices, people, setup, moveBoard, checkMovedDoor } from '../bench/setup.mjs';
import { until } from '../bench/wait.mjs';

export { devices, people };

export async function run(context) {
  const { step, expect } = context;
  const { owner, member, mini } = await setup(context);
  const move = await step('The Mini becomes the main computer.', () => moveBoard(context, owner, mini));
  await step.diagnostic('AnaLaptop reaches the main computer on its own door.', () => checkMovedDoor(owner, mini, move));
  let task;
  const title = 'Continue after the laptop goes offline';
  await step('Ana assigns a task.', async () => {
    task = (await owner.rpc('task.new', { owner: 'bench-ana', title, body: 'Work on the task.', time_box: '1h', request_id: randomUUID() })).task;
  });
  await step.notBuilt('Ana chooses her laptop.', 'Run on This device', async () => {
    if (await owner.shown('Back to app')) await owner.click('Back to app');
    await until('Ana opens Tasks', 30_000, async () => { await owner.click('Tasks'); return true; });
    await until('Ana opens the task', 30_000, async () => { await owner.click(title); return true; });
    await owner.click('Run on');
    await owner.click('This device');
    await expect.task(member, task).runsOn('AnaLaptop');
  });
  const restore = owner.fault.offline();
  try {
    await step.notBuilt('Ben sees why the task is waiting.', 'offline reason', async () => {
      if (await member.shown('Back to app')) await member.click('Back to app');
      await until('Ben opens Tasks', 30_000, async () => { await member.click('Tasks'); return true; });
      await until('Ben sees all requests', 30_000, async () => { await member.click('All'); return true; });
      await until('Ben opens the task', 30_000, async () => { await member.click(title); return true; });
      await expect.shown(member, 'AnaLaptop is offline');
      await expect.shown(member, 'Take over');
    });
    const check = expect.task(member, task);
    const baseline = await check.landedCount();
    await step.notBuilt('Ben takes the task over on the Mini.', 'Take over', async () => {
      await member.click('Take over');
      await member.click('Mini');
      await check.runsOn('Mini');
    });
    restore();
    await step.notBuilt('The laptop returns without taking the work back.', 'single delivery after takeover', async () => {
      await Promise.all([check.deliveredOnce(baseline), check.runsOn('Mini', { settleMs: 10_000 })]);
    });
  } finally { restore(); }
}
