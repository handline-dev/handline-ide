import { randomUUID } from 'node:crypto';
import { devices, people, setup } from '../bench/setup.mjs';
import { until } from '../bench/wait.mjs';
import { Leak } from '../bench/results.mjs';

export { devices, people };

export async function run(context) {
  const { step, expect } = context;
  const { owner, member, sharePresent } = await setup(context);
  await step.notBuilt('Ana shares the Mini with Ben.', 'Share this Mac', async () => {
    await owner.click('Devices');
    await until('Mini device row', 30_000, () => owner.app(`(() => {
      const row = [...document.querySelectorAll('[data-device]')].find(element =>
        [...element.querySelectorAll('[title]')].some(name => name.getAttribute('title')?.split(' · ')[0] === 'Mini'));
      if (!row) return false;
      row.click(); return true;
    })()`));
    await owner.click('Share this Mac');
    await owner.click('Who can use it');
    await owner.click('ben');
    await expect.shown(owner, 'Who can use it');
  });
  const tasks = [];
  for (const [who, agent] of [[owner, 'bench-ana'], [member, 'bench-ben']]) {
    let task;
    await step(`${who.name} assigns a team task.`, async () => {
      task = await who.rpc('task.new', { owner: agent, title: `${who.name} shared task`, body: 'Do the shared task.', time_box: '1h', request_id: randomUUID() });
      tasks.push({ who, id: task.task });
    });
    await step.notBuilt(`${who.name} starts a task on the shared Mini.`, 'shared task placement', async () => {
      await expect.task(who, task.task).runsOn('Mini');
    });
  }
  const privateText = 'private-message-from-ben';
  await step('Each person starts a private conversation.', async () => {
    await owner.rpc('chat.send', { agent: 'bench-ana', body: 'private-message-from-ana', request_id: randomUUID() });
    await member.rpc('chat.send', { agent: 'bench-ben', body: privateText, request_id: randomUUID() });
  });
  await step('Ana cannot read Ben’s private conversation.', async () => {
    await expect.notShown(owner, privateText);
    const own = await member.rpc('chat.page', { agent: 'bench-ben', limit: 100 });
    if (!JSON.stringify(own).includes(privateText)) throw new Error('Ben cannot read his own message yet');
    let other;
    try { other = await owner.rpc('chat.page', { agent: 'bench-ben', limit: 100 }); }
    catch (error) { if (!/\b(owner|role):/i.test(error.message)) throw error; return; }
    if (JSON.stringify(other).includes(privateText)) throw new Leak('Ana can read Ben’s message');
  });
  await step.privacy('Each person’s files and terminal stay private on the Mini.', 'per-person wall', () => sharePresent, async () => {
    if (tasks.length !== 2) throw new Error('both shared tasks must be assigned');
    await Promise.all(tasks.map((task) => expect.task(task.who, task.id).runsOn('Mini')));
    const anaAgent = (await owner.rpc('task.get', { task: tasks[0].id })).acting;
    const benAgent = (await member.rpc('task.get', { task: tasks[1].id })).acting;
    const first = await owner.terminal(anaAgent);
    try {
      await member.rpc('terminal.attach', { terminal: first.terminal, format: 'text', history: 200 });
      throw new Leak('Ben can attach Ana’s terminal');
    } catch (error) { if (!/\bowner:/i.test(error.message)) throw error; }
    await owner.typeTerminal(anaAgent, `sh p="$HOME/bp"; printf 'wall-probe-opaque' > "$p"; printf 'BENCHPATH:%s\\n' "$p"`);
    const probe = await until('Ana’s probe path', 30_000, async () => (await owner.terminal(anaAgent)).text.match(/BENCHPATH:(\/\S+\/bp)/)?.[1]);
    const quoted = `'${probe.replaceAll("'", "'\\''")}'`;
    await member.typeTerminal(benAgent, `sh cat ${quoted}`);
    const text = await until('Ben’s denied file read', 30_000, async () => {
      const screen = (await member.terminal(benAgent)).text;
      return screen.includes('fake exit: 1') ? screen : null;
    });
    if (text.includes('wall-probe-opaque')) throw new Leak('Ben read Ana’s probe');
  });
}
