import { navOf } from '@handline/app-core/shared';
import { qk, type Key } from '#src/index.ts';
import { keyOf } from '#src/reads.ts';
import { DAEMON as D } from '#test/harness.tsx';

// ---- the cache each authored row starts from, and the params it is called with ----

const msg = (id: number, over: object = {}) => ({
  id,
  at: 't',
  state_at: 't',
  from: 'me',
  to: 'a',
  state: 'queued',
  landing: 'queued',
  sending_reason: null,
  body: `m${id}`,
  delivered_at: null,
  typed_at: null,
  landed_at: null,
  parent: null,
  kind: 'message',
  tasks: [],
  ...over,
});
const chatSeed: [Key, unknown][] = [
  [qk.chatPage(D, 'a'), { pages: [{ messages: [msg(5)], items: [], tasks: [], more: false }], pageParams: [undefined] }],
];
export const task = (id: number, state: string) => ({
  id,
  from: 'founder',
  to: 'a',
  title: `t${id}`,
  state,
  time_box: null,
  parent: null,
  created: 't',
  delivered: null,
  done: null,
  hold_reason: null,
  block_reason: null,
  evidence: null,
});
export const taskSeed: [Key, unknown][] = [
  [[...qk.tasks(D), { state: 'open' }], { items: [task(7, 'doing'), task(8, 'draft'), task(9, 'queued')], more: false }],
  [qk.task(D, 7), { ...task(7, 'doing'), body: 'b' }],
  [qk.task(D, 8), { ...task(8, 'draft'), body: 'b' }],
  [qk.task(D, 9), { ...task(9, 'queued'), body: 'b' }],
];
const inboxItem = (id: number) => ({
  id,
  kind: 'decision',
  agent: 'a',
  title: 'x',
  body: '',
  evidence: null,
  task: null,
  created: 't',
  read: false,
  answered: false,
  options: [],
  prompt: null,
});
const inboxSeed: [Key, unknown][] = [[qk.inbox(D), { items: [inboxItem(1), inboxItem(2)], more: false }]];
const commentSeed: [Key, unknown][] = [[qk.task(D, 7), { id: 7, comments: [{ id: 1, task: 7, author: 'me', at: 't', text: 'old' }] }]];
const account = { name: 'x', label: 'x', recover: false };
const settingsSeed: [Key, unknown][] = [
  [['d', D, 'settings'], { values: { compact_at_task_end: false }, trust_folders: [], overrides: {} }],
];

const unreadSeed: [Key, unknown][] = [[qk.agents(D), { agents: [{ key: 'a', founder_unread: 2 }] }]];
const workspaceSeed: [Key, unknown][] = [
  [
    qk.resource(D, 'workspaces.list'),
    { workspaces: [{ key: 'w1', name: 'old', folder: '/a', added_folders: ['/b'], folders: [{ path: '/a' }, { path: '/b' }] }] },
  ],
];
const groupSeed: [Key, unknown][] = [...workspaceSeed, [qk.agents(D), { agents: [{ key: 'a', workspace: 'w1' }] }]];

/** [method, params, the cache it starts from, whether the cache must differ at once]. A verb the daemon decides leaves it as it was. */
const SB = [...qk.resource(D, 'sandbox.always'), 'w'] as const;
export const AUTHORED: [string, object, [Key, unknown][], boolean][] = [
  ['chat.send', { agent: 'a', body: 'hello' }, chatSeed, true],
  ['task.new', { owner: 'a', title: 'new', body: '', time_box: '1h' }, taskSeed, true],
  ['task.done', { task: 7, evidence: 'ok' }, taskSeed, true],
  ['task.queue', { tasks: [8] }, taskSeed, true],
  ['task.draft', { tasks: [9] }, taskSeed, true],
  ['task.edit', { task: 7, title: 'renamed' }, taskSeed, true],
  ['task.reopen', { task: 7 }, taskSeed, false],
  ['task.release', { task: 7 }, taskSeed, false],
  ['task.merge', { into: 7, tasks: [8, 9] }, taskSeed, true],
  ['task.comment.add', { task: 7, text: 'new' }, commentSeed, true],
  ['task.comment.edit', { task: 7, comment: 1, text: 'changed' }, commentSeed, true],
  ['task.comment.delete', { task: 7, comment: 1 }, commentSeed, true],
  ['inbox.mark_read', { ids: [1] }, inboxSeed, true],
  ['setting.set', { key: 'model', agent: 'a', value: 'opus' }, [[qk.agent(D, 'a'), { name: 'a', settings: { model: 'sonnet' } }]], true],
  ['setting.set', { key: 'compact_at_task_end', value: true }, settingsSeed, true],
  ['setting.set', { key: 'look', agent: 'a', value: 'hood/red/tan' }, [[qk.agents(D), { agents: [{ key: 'a' }] }]], true],
  [
    'setting.set',
    { key: 'effort', agent: 'a', value: 'high' },
    [
      [
        ['d', D, 'settings_list', { agent: 'a' }],
        { scope: 'agent', target: 'a', settings: [{ key: 'effort', value: 'low', differs: false }] },
      ],
    ],
    true,
  ],
  ['prefs.set', { changes: { nav: { pins: ['a'] } } }, [[qk.prefs(D), { nav: navOf(undefined) }]], true],
  ['setting.set', { account: 'x', key: 'label', value: 'Main' }, [[qk.accounts(D), { accounts: [account] }]], true],
  [
    'setting.set',
    { key: 'cellular_limit', value: false, device: 'n-1' },
    [
      [
        qk.resource(D, 'node.status'),
        {
          nodes: [
            { id: 'm', self: true, cellular_limit: true },
            { id: 'n-1', self: false, cellular_limit: true },
          ],
        },
      ],
    ],
    true,
  ],
  [
    'access.rule_remove',
    { agent: 'a', rule: 'Bash(npm test)', request_id: 'r' },
    [[['d', D, 'access', 'a'], { rules: [{ rule: 'Bash(npm test)', at: 't' }] }]],
    true,
  ],
  ['chat.seen', { agent: 'a', up_to: 3 }, unreadSeed, true],
  ['chat.seen_all', {}, unreadSeed, true],
  [
    'requests.seen_all',
    { workspace: 'w1' },
    [
      [
        qk.agents(D),
        {
          agents: [
            { key: 'a', workspace: 'w1' },
            { key: 'b', workspace: 'w2' },
          ],
        },
      ],
      [
        qk.resource(D, 'requests.view'),
        {
          ended: [
            { task: 7, by: 'a' },
            { task: 8, by: 'b' },
          ],
          counts: { new: 2 },
        },
      ],
    ],
    true,
  ],
  [
    'task.seen',
    { task: 7 },
    [[[...qk.resource(D, 'requests.view'), { decided_limit: 10 }], { ended: [{ task: 7 }, { task: 8 }], counts: { new: 2 } }]],
    true,
  ],
  ['daemon.pause', {}, [[qk.status(D), { starts_held: null, paused: null }]], true],
  ['daemon.resume', {}, [[qk.status(D), { starts_held: 'hold', paused: { until: null } }]], true],
  [
    'device.rename',
    { device: 'd-1', name: 'Air' },
    [
      [qk.resource(D, 'devices.list'), { devices: [{ id: 'd-1', name: 'Old' }] }],
      [qk.resource(D, 'node.status'), { nodes: [{ id: 'n-1', device: 'd-1', name: 'Old' }] }],
    ],
    true,
  ],
  [
    'device.notices',
    { replies: false },
    [[qk.resource(D, 'devices.list'), { devices: [{ id: 'd-1', current: true, notices: { replies: true } }] }]],
    true,
  ],
  ['workspace.set', { workspace: 'w1', name: 'new' }, workspaceSeed, true],
  ['workspace.set', { workspace: 'w1', remove_folder: '/a' }, workspaceSeed, true],
  ['workspace.set', { workspace: 'w1', add_folder: '/c' }, workspaceSeed, false],
  ['task.discard', { task: 7 }, taskSeed, true],
  ['groups.change', { workspace: 'w1', op: { op: 'make', name: 'Core', agents: ['a'] } }, groupSeed, true],
  ['desk.pin', { desk: '/desk-1', to: 'a' }, [[qk.desks(D, '/r'), { desks: [{ path: '/desk-1', pinned_to: '' }] }]], true],
  [
    'secret.mode',
    { agent: 'a1', name: 'X', runs_only: true },
    [[keyOf(D, 'secrets.list', { agent: 'a1' }), { secrets: [{ name: 'X', scope: 'agent', runs_only: false }] }]],
    true,
  ],
  ['lesson.remove', { id: 1 }, [[qk.lessons(D, 'a'), { items: [{ id: 1 }, { id: 2 }] }]], true],
  ['agent.memory.remove', { agent: 'a', name: 'x.md' }, [[qk.memory(D, 'a'), { notes: [{ file: 'x.md' }] }]], true],
  ['screen.always_remove', { bundle: 'com.a' }, [[qk.resource(D, 'screen.always'), { apps: [{ bundle: 'com.a' }] }]], true],
  ['sandbox.always_remove', { workspace: 'w', kind: 'cert', value: '' }, [[SB, { entries: [{ kind: 'cert', value: '' }] }]], true],
  [
    'warning.dismiss',
    { id: 'disk' },
    [[[...qk.resource(D, 'requests.view'), { decided_limit: 10 }], { alerts: [{ source: 'machine', id: 'disk' }] }]],
    true,
  ],
];
