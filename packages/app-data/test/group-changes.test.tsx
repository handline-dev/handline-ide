import { act } from 'react';
import { afterEach, expect, it } from 'vitest';
import { setup } from '@handline/fake-daemon/helpers';
import { applySeeds } from '@handline/fake-daemon/seeds';
import { byGroup, Store } from '@handline/app-core/shared';
import type { GroupOp } from '@handline/client';
import { useDirectory, useNav, useRead, useGroupChange, useGroupUndo } from '#src/index.ts';
import { mount, probe, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

/** The crew workspace of the fake daemon's groups seed, and its groups as a screen groups them. */
async function crew() {
  const { daemon, client } = setup();
  applySeeds(daemon, 'groups');
  const workspace = daemon.spaces.list().find((w) => w.name === 'crew')!.key;
  const store = new Store(client);
  const p = probe(() => ({
    change: useGroupChange(workspace),
    undo: useGroupUndo(workspace),
    history: useRead('groups.changes', { workspace }).data?.changes,
    dir: useDirectory(),
    agents: useRead('agents.list', {}).data?.agents ?? [],
    nav: useNav(),
  }));
  await mount(store, p.node);
  await act(async () => store.start());
  const grouped = () => {
    const { dir, agents } = p.get();
    const ws = dir.workspaces.find((w) => w.key === workspace) ?? null;
    return byGroup(
      ws,
      agents.filter((a) => a.workspace === workspace),
    );
  };
  const groups = () => grouped().map((g) => `${g.group?.name ?? '-'}: ${g.agents.map((a) => a.name).join(' ')}`);
  const id = (name: string) => grouped().find((g) => g.group?.name === name)!.group!.id;
  await until(() => p.get().history?.length === 3 && groups().length === 4 && p.get().nav.ready, 'the groups');
  return {
    workspace,
    daemon,
    client,
    store,
    get: p.get,
    groups,
    id,
    press: (op: GroupOp) => act(async () => p.get().change.mutate({ workspace, op })),
  };
}

const START = [
  '-: lead architect research lander',
  'Core: daemon-core daemon-tasks audit-daemon',
  'App: designer ui client town pixel ui-2',
  'Business: cpo legal',
];

it('a group change shows at the press and goes back, with the reason, when the daemon refuses it', async () => {
  const t = await crew();
  expect(t.groups()).toEqual(START);
  const release = t.daemon.knobs.hold('groups.change');
  await t.press({ op: 'move', agent: 'crew.ui', group: t.id('Core') });
  await t.press({ op: 'make', name: 'business', agents: ['crew.lander'] }); // the name is taken: the daemon refuses
  await until(() => t.groups().length === 5, 'both changes');
  await t.press({ op: 'move', agent: 'crew.cpo', group: t.id('business') }); // goes back with the group it names
  await until(() => t.groups().at(-1) === 'business: lander cpo', 'the move into it');
  expect(t.groups()).toEqual([
    '-: lead architect research',
    'Core: daemon-core daemon-tasks audit-daemon ui ui-2',
    'App: designer client town pixel',
    'Business: legal',
    'business: lander cpo',
  ]);
  release();
  await until(() => t.store.error, 'the refusal');
  expect(t.store.error).toBe("Couldn't change the groups: there is a group Business already");
  await until(() => t.groups().length === 4 && t.groups()[3] === START[3], 'the refused group gone');
  expect(t.groups()).toEqual([
    START[0],
    'Core: daemon-core daemon-tasks audit-daemon ui ui-2',
    'App: designer client town pixel',
    'Business: cpo legal',
  ]);
  expect(t.store.error).toBe("Couldn't change the groups: there is a group Business already");
  t.client.close();
});

it('a group made may be changed before the daemon has numbered it, keeps its agents meanwhile, and an undo puts them back', async () => {
  const t = await crew();
  const answer = t.daemon.knobs.hold('groups.change');
  const list = t.daemon.knobs.hold('workspaces.list'); // only the answer says the number yet
  await t.press({ op: 'make', name: 'Web', agents: ['crew.research'] });
  await until(() => t.groups().length === 5, 'the group made');
  expect(t.id('Web')).toBeLessThan(0);
  await t.press({ op: 'move', agent: 'crew.ui', group: t.id('Web') });
  await until(() => t.groups().at(-1) === 'Web: research ui ui-2', 'the move into it');
  const shown = t.groups();
  answer();
  await until(() => t.get().history?.length === 5, 'both taken');
  expect(t.id('Web')).toBeGreaterThan(0);
  expect(t.groups()).toEqual(shown);
  list();
  expect(
    t
      .get()
      .history!.map((c) => c.what)
      .slice(0, 2),
  ).toEqual(['moved ui from App to Web', 'made Web with research']);
  const undo = (i: number) => act(async () => void t.get().undo.mutate({ workspace: t.workspace, change: t.get().history![i].id }));
  await undo(0);
  await until(() => t.get().history?.length === 6, 'the first undo');
  await undo(2);
  await until(() => t.get().history?.length === 7 && t.groups().length === 4, 'the second');
  expect(t.groups()).toEqual(START);
  t.client.close();
});
