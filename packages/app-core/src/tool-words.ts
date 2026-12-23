// What an agent asks to do when it asks to use a tool, in a person's words: "run a command", never the tool's name. The daemon's
// prompt title says the same (go/internal/prompts, ToolTitle); keep the two in step.

import type { Prompt } from '@handline/client';
import { questionText } from '#src/model.ts';

// @sort-keys
const VERBS: Record<string, string> = {
  Agent: 'start a helper',
  Bash: 'run a command',
  Edit: 'change a file',
  Glob: 'find files',
  Grep: 'search files',
  MultiEdit: 'change a file',
  NotebookEdit: 'change a notebook',
  Read: 'read a file',
  Skill: 'use a skill',
  Task: 'start a helper',
  WebFetch: 'open a web page',
  WebSearch: 'search the web',
  Write: 'write a file',
};

/** The tool's ask as a verb phrase, lower case: `run a command`; a connected server's tool (`mcp__github__x`) is `use github`, and a
 *  tool with no verb here is `use <tool>`. */
export function toolVerb(tool: string | null | undefined): string {
  if (!tool) return 'use a tool';
  if (Object.hasOwn(VERBS, tool)) return VERBS[tool] ?? tool;
  const server = /^mcp__(?<server>[^_]+(?:_[^_]+)*?)__/.exec(tool)?.groups?.server;
  return `use ${server?.replace(/^claude_ai_/, '').replace(/_/g, ' ') ?? tool}`;
}

const FILE_TOOLS = new Set(['Edit', 'MultiEdit', 'NotebookEdit', 'Read', 'Write']);
export const capital = (w: string) => w.charAt(0).toUpperCase() + w.slice(1);

/** How an agent's prompt reads in a list and on its card. `title`: a permission's reason, else what it wants to do ("Run a command");
 *  a question's own words. `verb`: what it wants to do, capitalised. `target`: the command, a file's name, or nothing. `line`: the line
 *  under the title, the verb and the target when the reason took the title. `question`: a question's own words, or null. */
export function promptHead(p: Prompt): { title: string; verb: string; target: string; line: string; question: string | null } {
  const question = questionText(p);
  if (p.kind !== 'permission') {
    const asked = (p.kind === 'question' && question) || 'Question';
    return { title: asked, verb: 'Question', target: '', line: 'Question', question };
  }
  const verb = p.source === 'capture' ? `Capture ${p.app?.name ?? 'a window'}` : capital(toolVerb(p.tool));
  const command = p.command?.trim() ?? '';
  const target = p.tool && FILE_TOOLS.has(p.tool) ? (command.split('/').pop() ?? command) : command.split('\n')[0];
  const reason = p.reason?.trim();
  if (!reason) return { title: verb, verb, target, line: target, question };
  return { title: reason, verb, target, line: target ? `${verb} · ${target}` : verb, question };
}
