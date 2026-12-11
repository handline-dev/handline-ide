import { expect, test } from 'vitest';
import { toolVerb } from '#src/chat/tool-words.ts';

test('a tool ask reads as what it does, never the tool name', () => {
  expect(toolVerb('Bash')).toBe('run a command');
  expect(toolVerb('WebFetch')).toBe('open a web page');
  expect(toolVerb('mcp__github__create_issue')).toBe('use github');
  expect(toolVerb('mcp__my_server__go')).toBe('use my server');
  expect(toolVerb('mcp__claude_ai_Vercel__list_teams')).toBe('use Vercel');
  expect(toolVerb('constructor')).toBe('use constructor');
  expect(toolVerb('Zap')).toBe('use Zap');
  expect(toolVerb(null)).toBe('use a tool');
});
