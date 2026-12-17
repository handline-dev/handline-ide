import { act } from 'react';
import { afterEach, expect, it } from 'vitest';
import { setup } from '@handline/fake-daemon/helpers';
import { applySeeds } from '@handline/fake-daemon/seeds';
import { byTeam, Store } from '@handline/app-core/shared';
import type { TeamOp } from '@handline/client';
import { useDirectory, useNav, useRead, useTeamChange, useTeamUndo } from '#src/index.ts';
import { mount, probe, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

/** The crew workspace of the fake daemon's teams seed, and its teams as a screen groups them. */
async function crew() {
  const { daemon, client } = setup();
  applySeeds(daemon, 'teams');
  const workspace = daemon.spaces.list().find((w) => w.name === 'crew')!.key;
  const store = new Store(client);
  const p = probe(() => ({
    change: useTeamChange(workspace),
    undo: useTeamUndo(workspace),
    history: useRead('teams.changes', { workspace }).data?.changes,
    dir: useDirectory(),
    agents: useRead('agents.list', {}).data?.agents ?? [],
    nav: useNav(),
  }));
  await mount(store, p.node);
  await act(async () => store.start());
  const groups = () => {
    const { dir, agents } = p.get();
    const ws = dir.workspaces.find((w) => w.key === workspace) ?? null;
    return byTeam(
      ws,
      agents.filter((a) => a.workspace === workspace),
    );
  };
  const teams = () => groups().map((g) => `${g.team?.name ?? '-'}: ${g.agents.map((a) => a.name).join(' ')}`);
  const id = (name: string) => groups().find((g) => g.team?.name === name)!.team!.id;
  await until(() => p.get().history?.length === 3 && teams().length === 4 && p.get().nav.ready, 'the teams');
  return {
    workspace,
    daemon,
    client,
    store,
    get: p.get,
    teams,
    id,
    press: (op: TeamOp) => act(async () => p.get().change.mutate({ workspace, op })),
  };
}

const START = [
  '-: lead architect research lander',
  'Core: daemon-core daemon-tasks audit-daemon',
  'App: designer ui client town pixel ui-2',
  'Business: cpo legal',
];

it('a team change shows at the press and goes back, with the reason, when the daemon refuses it', async () => {
  const t = await crew();
  expect(t.teams()).toEqual(START);
  const release = t.daemon.knobs.hold('teams.change');
  await t.press({ op: 'move', agent: 'crew.ui', team: t.id('Core') });
  await t.press({ op: 'make', name: 'business', agents: ['crew.lander'] }); // the name is taken: the daemon refuses
  await until(() => t.teams().length === 5, 'both changes');
  await t.press({ op: 'move', agent: 'crew.cpo', team: t.id('business') }); // goes back with the team it names
  await until(() => t.teams().at(-1) === 'business: lander cpo', 'the move into it');
  expect(t.teams()).toEqual([
    '-: lead architect research',
    'Core: daemon-core daemon-tasks audit-daemon ui ui-2',
    'App: designer client town pixel',
    'Business: legal',
    'business: lander cpo',
  ]);
  release();
  await until(() => t.store.error, 'the refusal');
  expect(t.store.error).toBe("Couldn't change the teams: there is a team Business already");
  await until(() => t.teams().length === 4 && t.teams()[3] === START[3], 'the refused team gone');
  expect(t.teams()).toEqual([
    START[0],
    'Core: daemon-core daemon-tasks audit-daemon ui ui-2',
    'App: designer client town pixel',
    'Business: cpo legal',
  ]);
  expect(t.store.error).toBe("Couldn't change the teams: there is a team Business already");
  t.client.close();
});

it('a team made may be changed before the daemon has numbered it, keeps its agents meanwhile, and an undo puts them back', async () => {
  const t = await crew();
  const answer = t.daemon.knobs.hold('teams.change');
  const list = t.daemon.knobs.hold('workspaces.list'); // only the answer says the number yet
  await t.press({ op: 'make', name: 'Web', agents: ['crew.research'] });
  await until(() => t.teams().length === 5, 'the team made');
  expect(t.id('Web')).toBeLessThan(0);
  await t.press({ op: 'move', agent: 'crew.ui', team: t.id('Web') });
  await until(() => t.teams().at(-1) === 'Web: research ui ui-2', 'the move into it');
  const shown = t.teams();
  answer();
  await until(() => t.get().history?.length === 5, 'both taken');
  expect(t.id('Web')).toBeGreaterThan(0);
  expect(t.teams()).toEqual(shown);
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
  await until(() => t.get().history?.length === 7 && t.teams().length === 4, 'the second');
  expect(t.teams()).toEqual(START);
  t.client.close();
});
