// What an agent asks to do when it asks to use a tool, in a person's words: "run a command", never the tool's name. The daemon's
// prompt title says the same (go/internal/prompts, ToolTitle); keep the two in step.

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
