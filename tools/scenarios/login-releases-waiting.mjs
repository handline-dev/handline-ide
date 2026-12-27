import { randomUUID } from 'node:crypto';
import { devices, people, setup } from '../bench/setup.mjs';
import { until } from '../bench/wait.mjs';

export { devices, people };

export async function run(context) {
  const { step, expect } = context;
  const { owner, mini } = await setup(context, { loggedOut: true });
  const tasks = [];
  await step('Ana assigns two tasks.', async () => {
    for (const [agent, title] of [['bench-ana', 'First waiting task'], ['bench', 'Second waiting task']]) {
      const result = await owner.rpc('task.new', { owner: agent, title, body: 'Work on the task.', time_box: '1h', request_id: randomUUID() });
      tasks.push({ agent, title, id: result.task });
    }
  });
  await step.notBuilt('Ana picks the Mini for both tasks.', 'Run on', async () => {
    if (await owner.shown('Back to app')) await owner.click('Back to app');
    for (const task of tasks) {
      await until('Ana opens Tasks', 30_000, async () => { await owner.click('Tasks'); return true; });
      await until('Ana opens the task', 30_000, async () => { await owner.click(task.title); return true; });
      await owner.click('Run on');
      await owner.click('Mini');
    }
  });
  await step.notBuilt('Both agents show the same login wait.', 'login wait', async () => {
    for (const task of tasks) {
      await owner.openTaskAgent(task.id);
      await expect.shown(owner, 'Not logged in on Mini');
    }
  });
  let loggedIn = false;
  await step.notBuilt('One login starts both tasks.', 'login releases waiting agents', async () => {
    await owner.click('Log in');
    await owner.app(`(() => {
      const input = document.querySelector('input[aria-label="Code"]');
      if (!input) throw new Error('the login code field is unavailable');
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, 'bench-code');
      input.dispatchEvent(new Event('input', { bubbles: true }));
    })()`);
    await owner.click('Connect');
    await Promise.all(tasks.map((task) => expect.task(owner, task.id).runsOn('Mini')));
    loggedIn = true;
  });
  if (!loggedIn) await step('Log in on the Mini for the usage-wall check.', () => mini.fault.login('ana-fake', { from: owner }));
  const lift = await mini.fault.wall('ana-fake', { resetInMinutes: 30 });
  try {
    await step.notBuilt('The usage wall is shown as a wait.', 'usage wall', async () => {
      await owner.openTaskAgent(tasks[0].id);
      await expect.shown(owner, 'limit');
    });
  } finally { await lift(); }
  await step.notBuilt('Lifting the wall releases the work.', 'usage wall release', async () => {
    await Promise.all(tasks.map((task) => expect.task(owner, task.id).runsOn('Mini')));
  });
  await step('The account logs in while the Mini service is stopped.', async () => {
    await mini.fault.logout('ana-fake', { from: owner });
    const restart = await mini.fault.stopDaemon();
    try { await mini.fault.offlineLogin('ana-fake'); } finally { await restart(); }
  });
  await step.notBuilt('The restarted service releases the waiting work.', 'login level recovery', async () => {
    await Promise.all(tasks.map((task) => expect.task(owner, task.id).runsOn('Mini')));
  });
}
