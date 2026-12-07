import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { refusedStep, stepRows } from '#src/proposal-steps.ts';
import { MANY, PHRASE, PROPOSAL_KINDS, changeRows, decidedTitle, proposalTitle } from '#src/proposal-words.ts';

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
    "Change this machine's default rules",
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
  assert.deepEqual(changeRows('set model of handline.auditor to opus'), [{ what: 'Model', to: 'opus' }]);
  assert.deepEqual(changeRows('run: git push\ncwd: /x'), [{ text: 'run: git push' }, { text: 'cwd: /x' }]);
  assert.deepEqual(changeRows('retire agent handline.term-build'), [{ text: 'retire agent handline.term-build' }]);
});

test('a decided command run is called by its Why, ids as names, never by the command cut at an id', () => {
  const plain = (t: string) => t.replace(/<@(a\d+)>/g, (_, k: string) => nameOf(k));
  const run = { kind: 'run', agent: 'a10', title: 'run in /work, with its output told to <@a10>', diff: 'run: ls' };
  assert.equal(decidedTitle({ ...run, reason: 'The push needs <@a10> keychain.\nMore.' }, nameOf, plain), 'The push needs ui keychain.');
  assert.equal(decidedTitle({ ...run, reason: null }, nameOf, plain), 'Run a command');
  assert.equal(decidedTitle({ kind: 'mystery', agent: 'a10', title: 'mystery <@a10>', diff: '' }, nameOf, plain), 'mystery ui');
});

test('a rules change names each rule as the workspace page does', () => {
  assert.deepEqual(changeRows('land_by: (none) -> lander\nland_check: (none) -> hl land check\nreview_required: false -> true', 'rules'), [
    { what: 'Lands by', from: '(none)', to: 'lander' },
    { what: 'Check before landing', from: '(none)', to: 'hl land check' },
    { what: 'Review required', from: 'No', to: 'Yes' },
  ]);
  assert.deepEqual(changeRows('review_required: true', 'rules'), [{ what: 'Review required', to: 'Yes' }]);
  assert.deepEqual(changeRows('land_by: a -> b'), [{ what: 'Land by', from: 'a', to: 'b' }]);
});

test('a setting kept in thousands reads its values with the k', () => {
  assert.deepEqual(changeRows('context_k: 700 -> 250'), [{ what: 'Context', from: '700k', to: '250k' }]);
});
