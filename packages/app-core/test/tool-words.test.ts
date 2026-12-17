import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { Prompt } from '@handline/client';
import { promptHead, toolVerb } from '#src/tool-words.ts';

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

const ask = (over: Partial<Prompt>): Prompt => ({ id: '1', agent: 'a', kind: 'permission', lines: [], options: [], since: '', ...over });

test('promptHead: a reason leads, the verb and target under it', () => {
  const h = promptHead(ask({ tool: 'Bash', command: 'cp a b\nls', reason: 'Copy the output' }));
  assert.deepEqual([h.title, h.line], ['Copy the output', 'Run a command · cp a b']);
  assert.deepEqual(
    [promptHead(ask({ tool: 'Bash', command: 'ls' })).title, promptHead(ask({ tool: 'Bash', command: 'ls' })).line],
    ['Run a command', 'ls'],
  );
  assert.equal(promptHead(ask({ tool: 'Read', command: '/tmp/x/notes.md' })).line, 'notes.md');
  assert.equal(promptHead(ask({ source: 'capture', app: { bundle: 'b', name: 'Safari' } })).title, 'Capture Safari');
  const q = promptHead(ask({ kind: 'question', lines: ['Which one?', '1. A'], options: [{ key: '1', label: '1. A' }] }));
  assert.deepEqual([q.title, q.line], ['Which one?', 'Question']);
});
