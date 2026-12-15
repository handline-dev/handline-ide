import { test } from 'node:test';
import assert from 'node:assert/strict';
import { modelGroups, modelWord, saysTool, toolOfModel, type ToolModel } from '#src/models.ts';

const m = (tool: string, id: string, rest: Pick<ToolModel, 'family' | 'version' | 'short'>): ToolModel => ({
  tool,
  tool_title: tool === 'claude' ? 'Claude Code' : 'Codex',
  id,
  name: id,
  efforts: ['low', 'high'],
  default_effort: 'low',
  ...rest,
});
const models = [
  m('claude', 'claude-opus-5-5', { family: 'opus', version: '5.5', short: true }),
  m('claude', 'claude-opus-5', { family: 'opus', version: '5', short: false }),
  m('codex', 'gpt-6-luna', { family: 'luna', version: '6', short: true }),
];
const groups = (over: { tools?: string[]; own?: string; model?: string | null }) =>
  modelGroups({ models, tools: ['claude'], own: 'claude', model: 'opus', efforts: ['max'], ...over });

test('the menu shows only the tools the agent may move to, its own alone when it may move to none', () => {
  assert.deepEqual(
    groups({}).map((g) => g.tool),
    ['claude'],
  );
  assert.deepEqual(
    groups({ tools: ['codex', 'claude'] }).map((g) => g.title),
    ['Claude Code', 'Codex'],
  );
  assert.deepEqual(
    groups({ tools: [], own: 'codex', model: 'gpt-6-luna' }).map((g) => g.tool),
    ['codex'],
  );
});

test('older models fold behind the short list, and a current model no list holds joins them', () => {
  const [g] = groups({});
  assert.deepEqual([g.short.map((x) => x.id), g.more.map((x) => x.id)], [['claude-opus-5-5'], ['claude-opus-5']]);
  const last = groups({ model: 'mythos' })[0].more.at(-1);
  assert.deepEqual([last?.id, last?.family, last?.version, last?.efforts], ['mythos', 'mythos', '', ['max']]);
});

test('a model is said by its family and version, and by its id where that names neither', () => {
  assert.equal(modelWord('claude-opus-5-5[1m]'), 'opus 5.5');
  assert.equal(modelWord('claude-haiku-4-5-20251001'), 'haiku 4.5');
  assert.equal(modelWord('opus', models[0]), 'opus 5.5');
  assert.equal(modelWord('gpt-6-luna', models[2]), 'gpt-6-luna');
});

test('a tool is said once more than one is in use', () => {
  assert.equal(toolOfModel(models, 'opus'), 'claude');
  assert.equal(toolOfModel(models, 'gpt-6-luna'), 'codex');
  assert.equal(toolOfModel(models, 'gpt-5.2-codex'), 'codex', 'a model its list hides');
  assert.equal(toolOfModel(models, 'claude-opus-4-1'), 'claude', 'a claude id no list names');
  assert.equal(saysTool(['claude'], ['claude', undefined]), false);
  assert.equal(saysTool(['claude'], ['codex']), true);
});
