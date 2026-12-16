import assert from 'node:assert/strict';
import { test } from 'node:test';
import { toolVerb } from '#src/tool-words.ts';

test('a tool ask reads as what it does, never the tool name', () => {
  assert.equal(toolVerb('Bash'), 'run a command');
  assert.equal(toolVerb('WebFetch'), 'open a web page');
  assert.equal(toolVerb('mcp__github__create_issue'), 'use github');
  assert.equal(toolVerb('mcp__my_server__go'), 'use my server');
  assert.equal(toolVerb('mcp__claude_ai_Vercel__list_teams'), 'use Vercel');
  assert.equal(toolVerb('constructor'), 'use constructor');
  assert.equal(toolVerb('Zap'), 'use Zap');
  assert.equal(toolVerb(null), 'use a tool');
});
