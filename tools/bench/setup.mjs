import { randomUUID } from 'node:crypto';
import { setTimeout as sleep } from 'node:timers/promises';
import { until } from '../app-instance.mjs';
import { inviteJoin } from '../scenarios/invite-join.mjs';

export const people = [{ name: 'ana', plan: 'active' }, { name: 'ben' }];
export const devices = [
  { name: 'AnaLaptop', person: 'ana', board: true, network: 'lan' },
  { name: 'BenLaptop', person: 'ben', network: 'lan' },
  { name: 'Mini', person: 'ana', share: ['ana', 'ben'], network: 'lan' },
];

export async function setup(context, { miniNames = ['Mini'], loggedOut = false, publish = null } = {}) {
  const { step, device } = context;
  const press = (target, label) => until(`${target.name}: ${label}`, 30_000, async () => { await target.click(label); return true; });
  const owner = device('AnaLaptop');
  const member = device('BenLaptop');
  const workspace = async (caller, target, name, account) => {
    const machine = await target.node();
    const folder = target.scratchRepo(name);
    if (publish) await publish(name, folder); // a remote the other devices can copy the workspace from
    const created = await caller.rpc('workspace.create', { name, folder, machine, account, request_id: randomUUID() }, 120_000);
    const operation = await until(`${name} workspace operation`, 120_000, async () => {
      const value = await caller.rpc('operation.get', { operation: created.operation });
      return value.state === 'running' ? null : value;
    });
    if (operation.state !== 'done') throw new Error(operation.message || 'workspace did not start');
    const workspaces = (await caller.rpc('workspaces.list')).workspaces;
    if (!workspaces.some((entry) => entry.name === name && entry.machine === machine)) throw new Error(`${name} workspace is on the wrong device`);
  };
  await inviteJoin({ ...context, ownerName: 'AnaLaptop', memberName: 'BenLaptop' });
  await step('Name Ana’s laptop.', async () => {
    const id = await owner.node();
    const row = await until('AnaLaptop on the board', 60_000, async () => (await owner.rpc('node.status')).nodes.find((node) => node.id === id && node.device));
    await owner.rpc('device.rename', { device: row.device, name: owner.name, request_id: randomUUID() });
  });
  const joinedNodes = new Map();
  for (const name of miniNames) {
    const mini = device(name);
    await step(`${name} joins as Ana's second Mac.`, async () => {
      const offer = await owner.rpc('device.pair', { host: '::1', request_id: randomUUID() });
      if (!offer.web_link) throw new Error('the main computer made no connect link');
      await press(mini, 'I have a join link');
      await until(`${name} join field`, 30_000, () => mini.app(`(() => {
        const input = document.querySelector('input[aria-label="Link"]');
        if (!input) return false;
        Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, ${JSON.stringify(offer.web_link)});
        input.dispatchEvent(new Event('input', { bubbles: true })); return true;
      })()`));
      await press(mini, 'Join');
      await until(`${name} view choice`, 60_000, () => mini.shown('How do you want to see your agents?'));
      await press(mini, 'IDE');
      await press(mini, 'Continue');
      await press(mini, 'Not now');
      const row = await until(`${name} on the board`, 60_000, async () => {
        const id = await mini.node();
        return (await owner.rpc('node.status')).nodes.find((row) => row.id === id && row.device);
      });
      const node = await mini.node();
      await until(`${name} is online after joining`, 10_000, async () => (await owner.rpc('node.status')).nodes.some((row) => row.id === node && row.online));
      for (const [earlier, previous] of joinedNodes) {
        if (node === previous || await device(earlier).node() !== previous) throw new Error(`${name} replaced ${earlier} instead of joining as another device`);
      }
      joinedNodes.set(name, node);
      await owner.rpc('device.rename', { device: row.device, name, request_id: randomUUID() });
    });
    await step(`${name} shares this Mac with the team.`, async () => {
      await owner.rpc('setting.set', { key: 'share', device: await mini.node(), value: 'team', request_id: randomUUID() });
    });
  }
  const mini = device('Mini');
  await step('Ana adds and logs in her fake account.', async () => {
    await owner.rpc('account.add', { account: 'ana-fake', vendor: 'fake', request_id: randomUUID() });
    await owner.fault.login('ana-fake', { from: owner, master: owner });
    await mini.fault.login('ana-fake', { from: owner, master: owner });
  });
  await step('The Mini hosts a scratch workspace.', async () => {
    await workspace(owner, mini, 'bench', 'ana-fake');
  });
  await step('Ben adds and logs in his fake account.', async () => {
    await member.rpc('account.add', { account: 'ben-fake', vendor: 'fake', request_id: randomUUID() });
    await member.fault.login('ben-fake', { from: member, master: owner });
    await mini.fault.login('ben-fake', { from: member, master: owner });
  });
  await step('Both laptops open their own scratch workspaces.', async () => {
    await workspace(owner, owner, 'bench-ana', 'ana-fake');
    await workspace(member, member, 'bench-ben', 'ben-fake');
  });
  if (loggedOut) await step('Ana logs out on the Mini.', () => mini.fault.logout('ana-fake', { from: owner, master: owner }));
  const miniID = await mini.node();
  const row = (await owner.rpc('node.status')).nodes.find((node) => node.id === miniID && node.device);
  if (!row) throw new Error('cannot identify Mini for the share setting');
  const sharePresent = (await mini.rpc('settings.list', { device: row.device })).settings.some((setting) => setting.key === 'share');
  console.log(`share setting: ${sharePresent ? 'present' : 'absent'}`);
  return { owner, member, mini, sharePresent };
}

export async function moveBoard(context, owner, target) {
  const id = await target.node();
  const former = await owner.node();
  const logOffset = owner.daemonLog().length;
  const row = (await owner.rpc('node.status')).nodes.find((node) => node.id === id && node.device);
  if (!row) throw new Error(`cannot identify ${target.name} on the board`);
  await owner.rpc('device.make_master', { device: row.device, request_id: randomUUID() }, 120_000);
  await until(`${target.name} becomes main and ${owner.name} reconnects`, 120_000, async () => {
    const status = await owner.rpc('node.status');
    return status.master?.id === id && status.nodes.some((node) => node.id === former && node.online);
  });
  const route = await until(`${owner.name} logs its link to the main computer`, 120_000, () =>
    owner.daemonLog().slice(logOffset).match(/runner: linked to the main computer (?:at \S+|on a direct path|over the relay)/)?.[0]);
  console.log(`${owner.name}: ${route}`);
  context.board(target.name);
  for (const name of new Set(['AnaLaptop', 'BenLaptop', target.name])) {
    await until(`${name} reconnects to the main computer`, 120_000, async () => (await context.device(name).rpc('node.status')).master?.id === id);
  }
  const door = (await owner.rpc('node.status')).nodes.find((node) => node.id === id)?.door ?? null;
  console.log(`${target.name} main door: ${JSON.stringify(door)}`);
  return { logOffset, door };
}

export async function checkMovedDoor(owner, target, move, { waitMs = 75_000 } = {}) {
  const kept = JSON.parse(await owner.local('bench-door'));
  const door = move.door;
  console.log(`${owner.name} joined main door: ${JSON.stringify(kept)}; ${target.name} kept door: ${JSON.stringify(door)}`);
  const linked = () => [...owner.daemonLog().slice(move.logOffset).matchAll(/runner: linked to the main computer at (\S+)/g)]
    .some((match) => match[1] === door?.addr);
  if (door?.addr && kept.addr === door.addr && kept.fp === door.fp && linked()) return;
  const end = Date.now() + waitMs; // one leaveRelay interval, with time to make its next link
  while (Date.now() < end) {
    if (door?.addr && kept.addr === door.addr && kept.fp === door.fp && linked()) return;
    await sleep(1000);
  }
  const checked = JSON.parse(await owner.local('bench-door', '--dial'));
  const lines = owner.daemonLog().slice(move.logOffset).split('\n');
  const routes = lines.filter((line) => line.includes('runner: linked to the main computer')).slice(-5);
  if (door?.addr && checked.addr === door.addr && checked.fp === door.fp && linked()) return;
  const lastLink = lines.findLastIndex((line) => line.includes('runner: linked to the main computer'));
  const direct = lastLink >= 0 && lines[lastLink].includes('runner: linked to the main computer on a direct path') &&
    !lines.slice(lastLink + 1).some((line) => /runner: the link to the main computer .* ended:/.test(line));
  if (direct && !checked.error && door?.addr && checked.addr === door.addr && checked.fp === door.fp) {
    const ownerNode = await owner.node();
    const status = await owner.rpc('node.status');
    const connected = status.master?.id === await target.node() && status.nodes.some((node) => node.id === ownerNode && node.online);
    if (connected) {
      console.log(`${owner.name}: pinned door answered and its direct path remains connected to ${target.name}`);
      return;
    }
  }
  const reason = checked.error || (checked.addr !== door?.addr || checked.fp !== door?.fp
    ? 'joined and kept doors differ' : direct ? 'direct path did not remain connected to the new main computer' : 'door answered but the runner stayed off it');
  throw new Error(`${reason}; joined door ${JSON.stringify(checked)}; ${target.name} kept door ${JSON.stringify(door)}; routes ${JSON.stringify(routes)}`);
}
