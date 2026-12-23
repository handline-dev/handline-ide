import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { proposalRows, refusedStep, stepRows } from '#src/proposal-steps.ts';
import { MANY, PHRASE, PROPOSAL_KINDS, changeRows, decidedTitle, hangRow, proposalTitle } from '#src/proposal-words.ts';

const nameOf = (k: string) => ({ a10: 'ui' })[k] ?? k;

test('an HR proposal is called by what it does, with the name', () => {
  assert.equal(proposalTitle({ kind: 'context', agent: 'a10', title: 'context a10', diff: '' }, nameOf), "Change ui's prompt");
  assert.equal(
    proposalTitle({ kind: 'sandbox', agent: 'a10', title: 'sandbox a10', diff: 'run pnpm install outside the sandbox' }, nameOf),
    'Let ui run pnpm install outside the sandbox',
  );
  assert.equal(proposalTitle({ kind: 'sandbox', agent: 'a10', title: 'sandbox a10', diff: '' }, nameOf), "Widen ui's sandbox");
  assert.equal(proposalTitle({ kind: 'rules', agent: 'a10', title: 'rules a10', diff: '' }, nameOf), "Change ui's rules");
  assert.equal(
    proposalTitle({ kind: 'rules', agent: 'machine', title: 'rules machine', diff: '' }, nameOf),
    "Change this device's default rules",
  );
  assert.equal(proposalTitle({ kind: 'mystery', agent: 'a10', title: 'mystery a10', diff: '' }, nameOf), 'mystery a10');
});

test('a bundle is called by its steps', () => {
  const p = {
    kind: 'bundle',
    agent: '2 changes',
    title: 'bundle',
    diff: 'a\nb',
    changes: [
      { kind: 'settings', agent: 'a10' },
      { kind: 'context', agent: 'a10' },
    ],
  };
  assert.equal(proposalTitle(p, nameOf), "Change ui's settings, change ui's prompt");
  const three = {
    ...p,
    changes: [
      { kind: 'retire', agent: 'a4' },
      { kind: 'context', agent: 'a3' },
      { kind: 'context', agent: 'a8' },
    ],
  };
  assert.equal(proposalTitle(three, nameOf), 'Retire a4, change 2 prompts');
  const retire = { ...p, changes: ['b', 'r', 's', 'k'].map((agent) => ({ kind: 'retire', agent })) };
  assert.equal(proposalTitle(retire, nameOf), 'Retire b, r, s and 1 more');
});

test('a secret ask is called by how many values it asks for', () => {
  const ask = (n: number) => ({
    kind: 'secret',
    agent: 'a1',
    title: 'secret',
    diff: '',
    secret: { names: Array.from({ length: n }, () => ({})) },
  });
  assert.equal(
    proposalTitle(ask(3), (k) => k),
    'Add 3 secrets',
  );
  assert.equal(
    proposalTitle(ask(1), (k) => k),
    'Add a secret',
  );
  const ops = (...list: string[]) => ({ ...ask(0), secret: { names: list.map((op) => ({ op })) } });
  assert.equal(
    proposalTitle(ops('remove', 'remove'), (k) => k),
    'Delete 2 secrets',
  );
  assert.equal(
    proposalTitle(ops('mode'), (k) => k),
    'Change a secret',
  );
  assert.equal(
    proposalTitle(ops('add', 'remove', 'mode'), (k) => k),
    'Change 3 secrets',
  );
});

test('every step kind the contract names has a title alone and with others', () => {
  const spec = readFileSync(new URL('../../../contract/spec/team.json', import.meta.url), 'utf8');
  const said = /What the proposal does: (?<kinds>.*?) or bundle/.exec(spec)?.groups?.kinds ?? '';
  const kinds = said
    .replace(/\([^)]*\)/g, '')
    .split(/,| or /)
    .map((w) => w.trim())
    .filter(Boolean);
  assert.deepEqual([...kinds].sort(), [...PROPOSAL_KINDS].sort());
  for (const k of PROPOSAL_KINDS) {
    assert.ok(PHRASE[k], k);
    assert.ok(MANY[k], k);
  }
});

test('steps that are only a name fold into one row; one with detail or a choice keeps its own', () => {
  const retire = (agent: string, more = {}) => ({ kind: 'retire', agent, diff: `retire agent ${agent}`, ...more });
  const rows = stepRows(
    [
      retire('a1'),
      { kind: 'settings', agent: 'a10', diff: 'model: sonnet -> opus' },
      retire('a2'),
      retire('a3', { preflight: 'holds work', worktree: ['save', 'force'] }),
    ],
    nameOf,
  );
  assert.deepEqual(
    rows.map((r) => ('names' in r ? r.names : r.step.agent)),
    [['a1', 'a2'], 'a10', 'a3'],
  );
  assert.deepEqual(rows[0].at, [0, 2]);
  const sandbox = stepRows([{ kind: 'sandbox', agent: 'a10', diff: 'reach pypi.org' }], nameOf);
  assert.ok('step' in sandbox[0]);
  const add = (agent: string, job?: string) => ({ kind: 'add', agent, diff: `add agent ${agent}`, ...(job && { job }) });
  const jobs = stepRows([add('api', 'Fixes in shop-api'), add('web', 'Screens in shop-web'), add('kit')], nameOf);
  assert.deepEqual(
    jobs.map((r) => ('names' in r ? r.names : r.step.job)),
    ['Fixes in shop-api', 'Screens in shop-web', ['kit']],
  );
});

test('a refused apply is said on the step it names', () => {
  const e = 'step 4 of 7 (retire kit) failed: kit holds work. Nothing was changed: the steps before it were put back.';
  assert.deepEqual(refusedStep(e, 7), { at: 3, why: 'kit holds work.' });
  assert.deepEqual(refusedStep('locked', 1), { at: 0, why: 'locked' });
  assert.equal(refusedStep('locked', 2), null);
  assert.equal(refusedStep(null, 1), null);
});

test('change lines read as what, from and to', () => {
  assert.deepEqual(changeRows('model: sonnet -> opus'), [{ what: 'Model', from: 'sonnet', to: 'opus' }]);
  assert.deepEqual(changeRows('effort: high'), [{ what: 'Effort', to: 'high' }]);
  assert.deepEqual(changeRows('effort: high -> default medium'), [{ what: 'Effort', from: 'high', to: 'medium', reset: true }]);
  assert.deepEqual(changeRows('effort: high -> xhigh'), [{ what: 'Effort', from: 'high', to: 'extra high' }]);
  assert.deepEqual(changeRows('set model of handline.auditor to opus'), [{ what: 'Model', to: 'opus' }]);
  assert.deepEqual(changeRows('run: git push\ncwd: /x'), [{ text: 'run: git push' }, { text: 'cwd: /x' }]);
  assert.deepEqual(changeRows('retire agent handline.term-build'), [{ text: 'retire agent handline.term-build' }]);
});

test('a decided command run is called by its Why, ids as names, never by the command cut at an id', () => {
  const plain = (t: string) => t.replace(/<@(a\d+)>/g, (_, k: string) => nameOf(k));
  const run = { kind: 'run', agent: 'a10', title: 'run in /work, with its output told to <@a10>', diff: 'run: ls' };
  assert.equal(
    decidedTitle({ ...run, reason: 'The push needs <@a10> keychain.\nMore.' }, nameOf, { plain }),
    'The push needs ui keychain.',
  );
  assert.equal(decidedTitle({ ...run, reason: null }, nameOf, { plain }), 'Run a command');
  assert.equal(decidedTitle({ kind: 'mystery', agent: 'a10', title: 'mystery <@a10>', diff: '' }, nameOf, { plain }), 'mystery ui');
});

test('a change names each setting as the Settings screen does', () => {
  assert.deepEqual(changeRows('land_by: (none) -> lander\nland_check: (none) -> hl land check\nreview_required: false -> true', 'rules'), [
    { what: 'Merged by', from: '(none)', to: 'lander' },
    { what: 'Merge check', from: '(none)', to: 'hl land check' },
    { what: 'Review needed', from: 'No', to: 'Yes' },
  ]);
  assert.deepEqual(changeRows('review_required: true', 'rules'), [{ what: 'Review needed', to: 'Yes' }]);
  assert.deepEqual(changeRows('land_by: a -> b'), [{ what: 'Merged by', from: 'a', to: 'b' }]);
  assert.deepEqual(changeRows('cpu_limit_pct: 50'), [{ what: 'CPU limit', to: '50' }]);
});

test('a setting kept in thousands reads its values with the k', () => {
  assert.deepEqual(changeRows('context_k: 700 -> 250'), [{ what: 'Context limit', from: '700k', to: '250k' }]);
  assert.deepEqual(changeRows('set context k of x to 250'), [{ what: 'Context limit', to: '250k' }]);
});

test('a schedule reads as its When and Message, the message kept whole whatever it says', () => {
  assert.deepEqual(changeRows('schedule every minute: move a -> b: now for x.y', 'schedule'), [
    { what: 'When', to: 'Every minute' },
    { what: 'Message', to: 'move a -> b: now' },
  ]);
  assert.deepEqual(changeRows("stop x's schedule daily at 09:00: hi", 'schedule'), [
    { what: 'When', to: 'Daily at 09:00' },
    { what: 'Message', to: 'hi' },
  ]);
  assert.deepEqual(changeRows("change x's schedule daily at 09:00: hi\n  to daily at 10:00: hi", 'schedule'), [
    { what: 'When', from: 'Daily at 09:00', to: 'Daily at 10:00' },
    { what: 'Message', to: 'hi' },
  ]);
  assert.deepEqual(changeRows('something else', 'schedule'), [{ text: 'something else' }]);
});

test("a change in its own agent's chat names no one", () => {
  const p = { kind: 'schedule', agent: 'a', title: '', diff: "change a's schedule x: y\n to z: y" };
  assert.equal(
    proposalTitle(p, (k) => k, { chatOf: 'a' }),
    'Change schedule',
  );
  assert.equal(
    proposalTitle({ ...p, diff: 'schedule x: y for a' }, (k) => k, { chatOf: 'a' }),
    'New schedule',
  );
  assert.equal(
    proposalTitle(p, (k) => k, { chatOf: 'b' }),
    "Change a's schedule",
  );
  assert.equal(
    proposalTitle({ ...p, kind: 'retire' }, (k) => k, { chatOf: 'a' }),
    'Retire a',
  );
});

test('a hang is said by its whole address, or by the name of its file while that is kept', () => {
  const said = (h: Parameters<typeof hangRow>[0]) => {
    const { what, to, title } = hangRow(h);
    return { what, to, title };
  };
  const url = 'https://example.com/board?view=all#top';
  assert.deepEqual(said({ kind: 'link', ref: url, title: 'Board' }), { what: 'Page', to: url, title: 'Board' });
  assert.deepEqual(said({ kind: 'page', ref: '/usage', title: 'Usage' }), { what: 'Page', to: '/usage', title: 'Usage' });
  assert.deepEqual(said({ kind: 'picture', ref: 'a1', title: 'Use', file: { name: 'usage.png' } }), {
    what: 'Picture',
    to: 'usage.png',
    title: 'Use',
  });
  assert.deepEqual(said({ kind: 'file', ref: 'a1', title: 'Notes' }), { what: 'File', to: 'Notes', title: null });
  assert.deepEqual(said({ kind: 'file', ref: 'a1' }), { what: 'File', to: 'a1', title: null });
});

test("a hang's taken place is told from any other refusal", () => {
  const row = (error: string | null) => {
    const { moved, refused } = hangRow({ kind: 'link', ref: 'x' }, error);
    return { moved, refused };
  };
  assert.deepEqual(row(null), { moved: null, refused: null });
  assert.deepEqual(row('The place to hang this changed. Review the new place before allowing it.'), {
    moved: 'Place changed · Allow again',
    refused: null,
  });
  assert.deepEqual(row('the file is gone'), { moved: null, refused: 'the file is gone' });
});

test('a hang with no place says a full or unopened office shortly and any other reason as the daemon does', () => {
  const noPlace = (place_error?: string) => hangRow({ kind: 'link', ref: 'x', place_error }).noPlace;
  assert.equal(noPlace(), null);
  assert.deepEqual(noPlace('there is no free place for a screen: move or take something away first'), {
    said: 'No free place',
    inTown: true,
  });
  assert.deepEqual(noPlace('nobody has drawn this office yet: the owner opens it in the town once'), {
    said: 'Office not opened yet',
    inTown: true,
    onPhone: 'Open the office on your Mac',
  });
  assert.deepEqual(noPlace('there is no piece p2'), { said: 'There is no piece p2', inTown: false });
});

test("a hang's title is said only when it says more than its address or its file's name", () => {
  const link = (title?: string) => hangRow({ kind: 'link', ref: 'https://www.example.com/board/', title }).title;
  assert.equal(link(' Release board '), 'Release board');
  for (const same of [undefined, '', '  ', 'https://www.example.com/board/', 'Example.com/board', 'http://example.com/board '])
    assert.equal(link(same), null);
  const picture = (title: string) => hangRow({ kind: 'picture', ref: 'a1', title, file: { name: 'usage.png' } }).title;
  assert.deepEqual([picture('Usage.png'), picture('usage'), picture('This week')], [null, null, 'This week']);
});

test('a prompt change is called by the text it replaces, the rules by their workspace', () => {
  const teamOf = (k: string) => (k === 'a10' ? 'shop' : '');
  const title = (diff: string, opts: { chatOf?: string } = {}) =>
    proposalTitle({ kind: 'context', agent: 'a10', title: '', diff }, nameOf, { ...opts, teamOf });
  assert.equal(title('replace rules of <@a10>'), "Change shop's rules");
  assert.equal(title('replace rules of <@a10>', { chatOf: 'a10' }), "Change shop's rules");
  assert.equal(title('replace role of <@a10>'), "Change ui's role");
  assert.equal(title('replace base of <@a10>', { chatOf: 'a10' }), 'Change base');
  assert.equal(title('replace role of <@a10>\nreplace rules of <@a10>'), "Change ui's prompt");
  assert.equal(
    proposalTitle({ kind: 'context', agent: 'a9', title: '', diff: 'replace rules of <@a9>' }, nameOf),
    'Change workspace rules',
  );
  const step = (agent: string, file: string) => ({ kind: 'context', agent, diff: `replace ${file} of <@${agent}>` });
  const bundle = (...changes: ReturnType<typeof step>[]) =>
    proposalTitle({ kind: 'bundle', agent: '', title: '', diff: '', changes }, nameOf, { teamOf });
  assert.equal(bundle(step('a10', 'rules')), "Change shop's rules");
  assert.equal(bundle(step('a10', 'role'), step('a10', 'base')), "Change ui's prompt");
  assert.equal(bundle(step('a10', 'role'), step('a9', 'base')), 'Change 2 prompts');
});

test('a row of a text says which text and who reads it', () => {
  const step = (file: string) => ({ kind: 'context', agent: 'a10', file, diff: `replace ${file} of <@a10>`, after: 'x' });
  const rows = proposalRows({ kind: 'context', agent: 'a10', diff: '', changes: [step('rules'), step('role')] }, nameOf, () => 'shop');
  assert.deepEqual(
    rows.map((r) => 'step' in r && r.text),
    [
      { what: 'Rules', who: 'Every agent in shop' },
      { what: 'Role', who: 'ui' },
    ],
  );
  const alone = proposalRows({ kind: 'sandbox', agent: 'a10', diff: 'reach pypi.org' }, nameOf, () => '');
  assert.ok('step' in alone[0] && !alone[0].text);
});
