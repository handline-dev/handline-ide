// Which area of the fake daemon answers a method: the first module that owns it. A new method goes in its area's file and, if it is a new
// area, in the list here; daemon.ts is not touched.
import { callerNodeOf } from '#src/callernode.ts';
import { dayReport, markEndedRequestsSeen, requestsView } from '#src/requestsview.ts';
import { reportNumbers } from '#src/reportnumbers.ts';
import type { Actor, Outlook, Role, TaskDetail, Topic } from '@handline/contract';
import { outlookOf, statsOf } from '#src/usage.ts';
import { seatsOf } from '#src/usage-vendors.ts';
import type { FakeAccounts } from '#src/accounts.ts';
import type { FakeAgentContext } from '#src/agentcontext.ts';
import type { FakeAdmin } from '#src/admin.ts';
import type { CoreHost } from '#src/core.ts';
import { revokeDevice } from '#src/devicecalls.ts';
import { busyOn } from '#src/cliupdate.ts';
import type { FakeAttachments } from '#src/attachments.ts';
import type { FakeChat } from '#src/chat.ts';
import type { FakeDocs } from '#src/docs.ts';
import { viewerOf, type Conn } from '#src/conn.ts';
import { sessionsOn } from '#src/logout-stops.ts';
import { dataCopiesOf } from '#src/datacopies.ts';
import type { FakeInbox } from '#src/inbox.ts';
import type { Knobs } from '#src/knobs.ts';
import { mayLogInOn } from '#src/loginmay.ts';
import { badRequest, invalidParams, refused } from '#src/errors.ts';
import { OWNER } from '#src/names.ts';
import { landHandoff } from '#src/landhandoff.ts';
import type { Asker } from '#src/devicemay.ts';
import { accountValue } from '#src/account-values.ts';
import type { FakeRequests } from '#src/requests.ts';
import type { FakeSchedules } from '#src/schedules.ts';
import { screenCall, type FakeCaptures } from '#src/screen.ts';
import type { FakeSandboxAlways } from '#src/sandbox-always.ts';
import { checkConfig, regKnows, settingsRegCall } from '#src/settingsreg.ts';
import { isAgentField, refuseAgentSetting, setAgentField } from '#src/settings.ts';
import { dismissSwitch, noteSwitch, ranAs } from '#src/settingswitch.ts';
import { keeperOf } from '#src/tempview.ts';
import { toolOf, toolsOf } from '#src/toolmodels.ts';
import { DEFAULTS } from '#src/settings-defaults.ts';
import type { FakeScreens } from '#src/screens.ts';
import type { FakeWebTabs } from '#src/webtabs.ts';
import type { Script } from '#src/script.ts';
import { accountsReply, view, type Session } from '#src/session.ts';
import type { FakeTasks } from '#src/tasks.ts';
import { taskCall } from '#src/taskcall.ts';
import { withPictures } from '#src/taskpictures.ts';
import { controlMove, dismissMove, moveTask, seatPorts } from '#src/taskmove.ts';
import { agentDeviceMove, agentPlaces, controlAgentMove } from '#src/agentdevice.ts';
import { taskPlaces } from '#src/taskplaces.ts';
import type { FakeWork } from '#src/workroom.ts';
import type { FakeWorkspaces } from '#src/workspaces.ts';
import type { FakeRules } from '#src/workspacerules.ts';
import type { FakeOffices } from '#src/office.ts';
import type { FakeGroups } from '#src/groups.ts';
import type { FakeSetup } from '#src/setup.ts';
import { cancelAction } from '#src/actioncancel.ts';
import { accountActions } from '#src/accountaction.ts';
import { followAccounts, githubOf } from '#src/github.ts';
import { holdPlaced } from '#src/heldon.ts';
import { unsharedOf } from '#src/unshared.ts';
import { ownTasksPreviewCall } from '#src/own-tasks-preview.ts';
import { shareAsks } from '#src/shareasks.ts';
import { closeScreen, HOLDING, holdScreen, markScreen } from '#src/screencalls.ts';

/** What the areas need of the daemon that hosts them. */
export interface ModuleHost extends Pick<CoreHost, 'conns' | 'people'> {
  readonly sessions: Map<string, Session>;
  iso(): string;
  readonly knobs: Knobs;
  readonly accounts: FakeAccounts;
  readonly admin: FakeAdmin;
  readonly work: FakeWork;
  readonly spaces: FakeWorkspaces;
  readonly rules: FakeRules;
  readonly offices: FakeOffices;
  readonly groups: FakeGroups;
  readonly setup: FakeSetup;
  readonly context: FakeAgentContext;
  readonly schedules: FakeSchedules;
  readonly screens: FakeScreens;
  readonly captures: FakeCaptures;
  readonly sandboxAlways: FakeSandboxAlways;
  readonly webTabs: FakeWebTabs;
  readonly docs: FakeDocs;
  readonly requests: FakeRequests;
  readonly uploads: FakeAttachments;
  readonly inbox: FakeInbox;
  readonly tasks: FakeTasks;
  readonly chat: FakeChat;
  readonly script: Script;
  emit(topic: Topic, type: string, f?: { agent?: string; data?: Record<string, unknown> }): void;
  session(agent: unknown): Session;
  actor(c: Conn): Actor;
  publishStatus(): void;
}

type Ok = (said: string, extra?: object) => object;
export type Call = { d: ModuleHost; c: Conn; method: string; p: Record<string, unknown>; ok: Ok };
type Area = (call: Call) => { value: unknown } | null;

/** The agents the pause held let go: every task on resume, else the one sent now. */
function release(d: ModuleHost, task: number | null): void {
  for (const s of d.sessions.values()) {
    const st = s.fx.view?.status;
    if (st?.reason !== 'paused') continue;
    const tasks = task === null ? [] : st.tasks.filter((t) => t !== task);
    s.fx.view = { ...s.fx.view, status: tasks.length ? { ...st, tasks } : undefined };
    d.emit('agents', 'agent.changed', { agent: s.fx.name, data: view(s, d.tasks) as unknown as Record<string, unknown> });
  }
}

/** setting.set of a machine's cpu_limit_pct, cellular_limit or own_tasks: its row and the nodes feed move. */
function nodeSetting({ d, method, p, ok }: Call): { value: unknown } | null {
  if (method !== 'setting.set' || p.device == null || !['cpu_limit_pct', 'cellular_limit', 'own_tasks'].includes(String(p.key)))
    return null;
  const reset = p.reset === true;
  if (reset === (p.value !== undefined && p.value !== null)) throw badRequest('give value or reset, not both', 'value');
  const [type, word] = p.key === 'cellular_limit' ? ['boolean', 'bool'] : p.key === 'own_tasks' ? ['string', 'choice'] : ['number', 'int'];
  if (!reset && typeof p.value !== type) throw badRequest(`${String(p.key)} takes a ${word} value`, 'value');
  const { id, reply } = d.admin.setNode({ node: String(p.device), key: String(p.key), value: p.reset === true ? null : p.value }, ok);
  d.emit('devices', 'device.changed', { data: d.admin.device(id) });
  d.emit('nodes', 'nodes.changed');
  return { value: reply };
}

/** setting.set of a machine's share, by its own person only (an agent's for the owner, once it has the owner's OK). */
function shareSetting({ d, c, method, p, ok }: Call): { value: unknown } | null {
  if (method !== 'setting.set' || p.key !== 'share' || p.device == null) return null;
  if ((p.reset === true) === (p.value !== undefined && p.value !== null)) throw badRequest('give value or reset, not both', 'value');
  const node = String(p.device);
  const said = d.admin.shares.set({ key: p.key, node }, p.reset === true ? null : p.value, askerOf(c));
  d.emit('device_asks', 'device.ask_changed', { agent: OWNER });
  const lent = [...d.admin.lent].find(([, l]) => l.node === node)?.[0];
  if (lent) d.emit('devices', 'device.changed', { data: d.admin.device(lent) });
  d.emit('nodes', 'nodes.changed');
  tellHeld(d);
  return { value: ok(said) };
}

/** Each agent whose held_on moved with a Share or a take-back is told again. */
function tellHeld(d: ModuleHost): void {
  for (const s of holdPlaced(d))
    d.emit('agents', 'agent.changed', { agent: s.fx.name, data: view(s, d.tasks) as unknown as Record<string, unknown> });
}

/** node.unshared_preview: what a Share not yet written would leave, read before the setting is. */
function unsharedPreview({ d, c, method, p }: Call): { value: unknown } | null {
  return method === 'node.unshared_preview' ? { value: unsharedOf(d).preview(c, p) } : null;
}

/** node.sessions.stop: sessions a machine no longer shares with their person are taken back, by that person or the owner. */
function stopSessions({ d, c, method, p }: Call): { value: unknown } | null {
  if (method !== 'node.sessions.stop') return null;
  const value = unsharedOf(d).stop(c, p);
  if (value.taken.length) {
    d.emit('nodes', 'nodes.changed');
    tellHeld(d);
  }
  return { value };
}

/** settings.list and setting.set of a person's own account_split, by that person only; each of their accounts' rows is told again. */
function personSetting({ d, c, method, p, ok }: Call): { value: unknown } | null {
  if (p.person == null || (method !== 'setting.set' && method !== 'settings.list')) return null;
  const person = String(p.person);
  if (method === 'settings.list') return { value: { scope: 'person', target: person, settings: [d.accounts.placement.row(person)] } };
  if (p.key !== 'account_split') throw badRequest(`${String(p.key)} is not kept at person`, 'person');
  if ((p.reset === true) === (p.value !== undefined && p.value !== null)) throw badRequest('give value or reset, not both', 'value');
  const said = d.accounts.placement.set(person, p.reset === true ? null : p.value, c.caller.kind === 'agent' ? '' : c.caller.key);
  for (const a of d.accounts.list().accounts) if (a.person?.key === person) d.emit('accounts', 'account.changed', { data: a });
  return { value: ok(said) };
}

/** setting.set of an account's own value. */
function rowSetting({ d, method, p, ok }: Call): { value: unknown } | null {
  if (method !== 'setting.set') return null;
  if (typeof p.account === 'string') {
    const key = String(p.key);
    d.accounts.set({ account: p.account, [key]: accountValue(key, p) });
    return { value: ok('Saved.') };
  }
  return null;
}

/** setting.set of an agent's own field or a config.yaml value (at an agent, its own): the registry's rows follow where they list it. */
function fieldOrConfig({ d, method, p, ok }: Call): { value: unknown } | null {
  if (method !== 'setting.set' || p.workspace != null || p.device != null || p.account != null) return null;
  const key = String(p.key);
  const value = p.reset === true ? null : p.value;
  const s = typeof p.agent === 'string' ? d.sessions.get(p.agent) : undefined; // the registry's own sample agents have no session
  if (s && isAgentField(key)) {
    const tools = toolsOf(d.accounts.list().accounts, s.settings.vendor ?? 'claude');
    const keeper = d.sessions.get(keeperOf(d.sessions, s.fx.name, key)) ?? s;
    const was = ranAs(s);
    setAgentField({ s, keeper, key, value, tools, defaults: d.admin.effortDefaults() });
    if (key === 'model' || key === 'effort') noteSwitch(s, was);
    d.emit('nodes', 'nodes.changed'); // node.status lists its agents
  } else if (key in DEFAULTS) {
    if (key === 'cluster_name' && p.reset === true) throw badRequest('cluster_name is never cleared', 'reset');
    if (p.reset !== true) checkConfig(key, value);
    if (!d.admin.overrides.set(p.agent, { [key]: value })) d.admin.set({ [key]: value }); // at an agent, its own
    if (key === 'cluster_name') d.emit('nodes', 'nodes.changed'); // node.status's rows
  } else return null;
  return (regKnows(key) ? settingsRegCall(d, method, p) : null) ?? { value: ok('Saved.') };
}

/** agent.move (and move_now, as agent.move) to another tool's account names the model it runs there, refused without one or with one that
 * tool does not run; as the daemon, the model (and with it the tool) is written as the move runs: now for an agent not mid-turn, which
 * the handler then moves; a kept move keeps it in pending_move. An account the fake does not know is left to the handler. */
function moveModel({ d, method, p }: Call): null {
  if (method !== 'agent.move' && method !== 'agent.move_now') return null;
  if (p.model !== undefined && (typeof p.model !== 'string' || !p.model.trim()))
    throw invalidParams('model is a model id, as agent.options lists it in tool_models', 'model');
  const s = typeof p.agent === 'string' ? d.sessions.get(p.agent) : undefined;
  if (!s) return null;
  const kept = s.fx.view?.pending_move;
  const named = typeof p.account === 'string' && p.account ? p.account : undefined;
  if (!named && p.model !== undefined) throw invalidParams('model goes with the account it runs on', 'model');
  const account = named ?? kept?.to;
  const model = named ? p.model?.trim() : kept?.model;
  const to = d.accounts.list().accounts.find((a) => a.name === account)?.vendor;
  if (!account || !to) return null;
  if (!model) {
    if (to !== (s.settings.vendor ?? 'claude')) throw refused({ gate: 'state', reason: `${account} runs another tool: name the model` });
    return null;
  }
  if (toolOf(model) !== to) throw refused({ gate: 'state', reason: `${account} does not run model '${model}'` });
  if (s.state === 'running') return null; // a kept move writes it when it runs
  setAgentField({ s, keeper: s, key: 'model', value: model, tools: [to], defaults: d.admin.effortDefaults() });
  return null;
}

/** agent.places and agent.device.move, move_now and move_cancel. */
function agentDevice({ d, c, method, p, ok }: Call): { value: unknown } | null {
  if (method !== 'agent.places' && !method.startsWith('agent.device.move')) return null;
  const callerNode = () => callerNodeOf(c.caller, (id) => d.admin.lent.get(id)?.node);
  const { admin, sessions, tasks, accounts } = d;
  const call = { tasks, admin, sessions, accounts, p, caller: c.caller, callerNode, now: d.iso(), ...seatPorts(d) };
  if (method === 'agent.places') return { value: agentPlaces(call) };
  if (method === 'agent.device.move') return { value: agentDeviceMove(call, (s) => d.script.interruptTurn(s, d.actor(c))) };
  controlAgentMove(call, method, c.role === 'owner');
  return { value: ok(method === 'agent.device.move_now' ? 'Moving now.' : 'Cancelled.') };
}

/** The rest of the settings; an agent given a look is told of on its feed. */
function settingOrLook({ d, method, p }: Call): { value: unknown } | null {
  const said = settingsRegCall(d, method, p);
  const s = method === 'setting.set' && p.key === 'look' ? d.sessions.get(String(p.agent)) : undefined;
  if (s) d.emit('agents', 'agent.changed', { agent: s.fx.name, data: view(s, d.tasks) as unknown as Record<string, unknown> });
  return said;
}

export { followAccounts, githubOf };
function github({ d, c, method, p, ok }: Call): { value: unknown } | null {
  if (!method.startsWith('github.')) return null;
  if (method === 'github.connect') mayLogInOn(d, c, p.machine);
  return { value: githubOf(d).call(method, p, { caller: c.caller.key, ok }) };
}

/** action.cancel: the action of any kind with this id, cancelled as its kind's own cancel does. */
function actionCancel({ d, c, method, p, ok }: Call): { value: unknown } | null {
  if (method !== 'action.cancel') return null;
  return {
    value: cancelAction([d.spaces.moves, d.tasks.deviceMoves, accountActions(d.accounts), githubOf(d)], p, {
      role: c.role,
      caller: c.caller.key,
      ok,
    }),
  };
}

/** action.dismiss of a task's move, or an update or make-main result; a workspace move's is the workspaces module's. */
function actionDismiss({ d, method, p, ok }: Call): { value: unknown } | null {
  if (method !== 'action.dismiss' || typeof p.action !== 'number') return null;
  if (dismissMove(d.tasks, p.action)) return { value: ok('Done.') };
  if (dismissSwitch(d, p.action)) return { value: ok('Done.') };
  const seen = d.admin.nodeUpdate.actions.dismiss(p.action);
  if (seen === 'none') return null;
  if (seen === 'running') throw refused({ gate: 'state', reason: 'The action is still running: it can be hidden once it has ended.' });
  d.emit('nodes', 'nodes.changed', { data: {} });
  return { value: ok('Done.') };
}

const AREAS: Area[] = [
  actionDismiss,
  actionCancel,
  github,
  ({ d, method }) => (method.startsWith('data.') ? { value: dataCopiesOf(d).call(method) } : null),
  personSetting,
  ({ c, method, p }) => {
    if (method === 'setting.set') refuseAgentSetting(c.caller, p);
    return null;
  },
  nodeSetting,
  shareSetting,
  (call) => shareAsks(call, tellHeld),
  stopSessions,
  unsharedPreview,
  ownTasksPreviewCall,
  rowSetting,
  fieldOrConfig,
  moveModel,
  agentDevice,
  ({ d, method, p, ok }) => (method === 'setting.set' ? d.spaces.setting(p, ok) : null),
  ({ d, c, method, p, ok }) => {
    if (method === 'accounts.list' && d.knobs.accounts) return { value: accountsReply(d.knobs.accounts, [...d.sessions.values()]) };
    if (!/^accounts?\./.test(method)) return null;
    const call = { p, accepted: ok, sessionsOn: sessionsOn(d, d.actor(c)), machine: () => mayLogInOn(d, c, p.machine) };
    return { value: c.role === 'member' ? d.accounts.memberCall(c.caller.key, method, call) : d.accounts.call(method, call) };
  },
  ({ d, c, method, p, ok }) => {
    if (!d.admin.owns(method)) return null;
    if (method === 'device.revoke') {
      revokeDevice(d, c, p.device);
      return { value: ok('Revoked.') };
    }
    const own = c.caller.kind === 'device' ? c.caller.device : undefined;
    if (method === 'stats.get' && p.window !== undefined && p.window !== '24h' && p.window !== '7d')
      throw invalidParams('window is 24h or 7d', 'window');
    // stats.outlook's budget reads each account's own fee.
    const value =
      method === 'stats.outlook'
        ? outlookOf({
            nowIso: d.iso(),
            range: String(p.range) as Outlook['range'],
            ...seatsOf(d.accounts),
            justReset: d.knobs.usageReal,
          })
        : method === 'stats.get'
          ? statsOf(d.iso(), p.window === '7d' ? '7d' : '24h', { real: d.knobs.usageReal })
          : d.admin.call(
              method,
              method === 'device.notices' || method === 'device.push_token'
                ? { ...p, device: own }
                : method === 'devices.list' || method === 'device.update' || method === 'device.make_master'
                  ? { ...p, asker: askerOf(c) }
                  : method === 'device.update_cli' || method === 'device.install_cli' || method === 'device.cli_update'
                    ? { ...p, asker: askerOf(c), busy: (node: string, vendor: string) => busyOn(d, node, vendor) }
                    : p,
              ok,
            );
    if (method === 'device.update') d.emit('devices', 'device.changed', { data: d.admin.device(String(p.device)) });
    if (method === 'device.rename') d.emit('devices', 'device.changed', { data: d.admin.deviceNamed(String(p.name).trim()) });
    if (method === 'device.rename') d.emit('nodes', 'nodes.changed');
    if (method === 'device.notices' || method === 'device.push_token')
      d.emit('devices', 'device.changed', { data: d.admin.device(String(own)) });
    // starts_held follows the hold.
    if (['daemon.pause', 'daemon.resume'].includes(method)) d.publishStatus();
    if (method === 'daemon.resume' || method === 'task.send_now') release(d, method === 'task.send_now' ? Number(p.task) : null);
    return { value };
  },
  ({ d, method, p, ok }) => (d.work.owns(method) ? { value: d.work.call(method, p, ok) } : null),
  ({ d, c, method, p, ok }) =>
    d.spaces.owns(method) ? { value: d.spaces.call({ method, p, ok, actor: d.actor(c), person: viewerOf(c) }) } : null,
  ({ d, method, p }) => (d.rules.owns(method) ? { value: d.rules.rules(p) } : null),
  ({ d, c, method, p }) => (method === 'land.handoff' ? { value: landHandoff(d, c, p) } : null),
  ({ d, c, method, p, ok }) =>
    d.offices.owns(method) ? { value: d.offices.call({ method, p, ok, actor: d.actor(c), owner: c.role === 'owner' }) } : null,
  ({ d, method, p, ok }) => (d.setup.owns(method) ? { value: d.setup.call(method, p, ok) } : null),
  ({ d, c, method, p }) =>
    d.groups.owns(method) ? { value: d.groups.call({ method, p, by: { key: c.caller.key, role: c.role } }) } : null,
  ({ d, c, method, p, ok }) => (d.context.owns(method) ? { value: d.context.call({ method, p, ok, actor: d.actor(c) }) } : null),
  (call) => (call.method === 'screen.close' ? { value: closeScreen(call) } : null),
  (call) => (HOLDING.includes(call.method) ? { value: holdScreen(call) } : null),
  (call) => (call.method === 'screen.stop' || call.method === 'screen.need' ? { value: markScreen(call) } : null),
  ({ d, c, method, p, ok }) => (d.screens.owns(method) ? { value: d.screens.call({ method, p, c, who: c.caller.name, ok }) } : null),
  ({ d, c, method, p }) => (d.webTabs.owns(method) ? { value: d.webTabs.call(method, p, c) } : null),
  ({ d, c, method, p }) => (d.docs.owns(method) ? { value: d.docs.call(method, p, c) } : null),
  ({ d, method }) => screenCall(method, d.iso()),
  ({ d, method, p, ok }) => (d.captures.owns(method) ? { value: d.captures.call(method, p, ok) } : null),
  ({ d, method, p, ok }) => (d.sandboxAlways.owns(method) ? { value: d.sandboxAlways.call(method, p, ok) } : null),
  ({ d, c, method, p }) => {
    // An owner's always on a capture prompt keeps its app; the answer itself is the session's (handlers.ts).
    if (method === 'prompt.answer') d.captures.answered(d.sessions.get(String(p.agent))?.prompt, p, c.role);
    return null;
  },
  settingOrLook,
  ({ d, method, p }) => (d.schedules.owns(method) ? { value: d.schedules.call(method, p) } : null),
  ({ d, c, method, p, ok }) => {
    if (method === 'requests.view') return { value: requestsView(d, p, viewerOf(c)) };
    if (method === 'requests.seen_all') {
      const marked = markEndedRequestsSeen(d, p, viewerOf(c));
      return { value: { ...ok('ended requests are marked seen'), marked } };
    }
    return null;
  },
  ({ d, method }) => (method === 'report.day' ? { value: dayReport(d) } : null),
  ({ d, method, p }) => (method === 'report.numbers' ? { value: reportNumbers(d, p) } : null),
  ({ d, method, p, ok }) => (d.requests.owns(method) ? { value: d.requests.call(method, p, ok) } : null),
  ({ d, method, p, ok }) => (method === 'attachment.remove' ? { value: removeAttachment(d, p, ok) } : null),
  ({ d, c, method, p, ok }) =>
    method.startsWith('attachment.') ? { value: d.uploads.call(method, p, { person: c.caller.key, ok }) } : null,
  ({ d, method, p, ok }) => (method.startsWith('inbox.') ? { value: d.inbox.call({ method, p, accepted: ok }) } : null),
  ({ d, c, method, p }) => (d.tasks.serves(method) ? { value: taskOf({ d, c, method, p }) } : null),
];

/** attachment.remove: the count of messages, briefs and comments naming the image, then, unless a dry run, the removal everywhere. */
function removeAttachment(d: ModuleHost, p: Record<string, unknown>, ok: Ok): object {
  const id = String(p.id);
  if (p.dry_run !== undefined && typeof p.dry_run !== 'boolean') throw invalidParams('dry_run is true or false', 'dry_run');
  const dry = p.dry_run === true;
  if (!d.uploads.remove(p.id, dry)) return ok('It was removed already.', { removed_from: 0 });
  const n = d.chat.naming(id) + d.tasks.naming(id);
  if (dry) return ok(`Deletes it from ${n} place${n === 1 ? '' : 's'}.`, { removed_from: n });
  d.chat.remark((x) => d.uploads.marked(x));
  d.tasks.remark((x) => d.uploads.marked(x));
  for (const topic of ['chat', 'tasks'] as const) d.emit(topic, 'attachment.removed', { data: { id } });
  return ok(`Deleted from ${n} place${n === 1 ? '' : 's'}.`, { removed_from: n });
}

function taskOf({ d, c, method, p }: { d: ModuleHost; c: Conn; method: string; p: Record<string, unknown> }): unknown {
  const callerNode = () => callerNodeOf(c.caller, (id) => d.admin.lent.get(id)?.node);
  const { admin, sessions, tasks } = d;
  const answer = taskCall({
    tasks,
    method,
    p,
    person: c.caller.name,
    identity: c.caller.key,
    viewer: viewerOf(c),
    agent: c.role === ('agent' satisfies Role),
    script: d.script,
    callerNode,
    move: () =>
      moveTask({ tasks, admin, sessions, accounts: d.accounts, p, caller: c.caller, callerNode, now: d.iso(), ...seatPorts(d) }, (s) =>
        d.script.interruptTurn(s, d.actor(c)),
      ),
    control: () => controlMove(tasks, method, { p, caller: c.caller, owner: c.role === 'owner' }),
    places: () =>
      taskPlaces({ tasks, admin, sessions, accounts: d.accounts, p, caller: c.caller, callerNode, now: d.iso(), ...seatPorts(d) }),
  });
  return method === 'task.get' ? withPictures(answer as TaskDetail, d.uploads) : answer;
}

/** The area's answer to the method; null for a method none of them owns. */
export function moduleCall(call: Call): { value: unknown } | null {
  for (const area of AREAS) {
    const answer = area(call);
    if (answer) return answer;
  }
  return null;
}

/** Who a connection is as a device control sees it: an agent asks for the owner it works for. */
const askerOf = (c: Conn): Asker => ({ person: c.caller.kind === 'agent' ? OWNER : c.caller.key, role: c.role });
