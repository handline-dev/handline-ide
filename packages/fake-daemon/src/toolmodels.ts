// Each tool's models as agent.options lists them, and the tool a model moves an agent to (setting.set model), as the Go daemon has them.
import type { Settings, ToolModel } from '@handline/contract';
import { DEFAULTS, EFFORTS } from '#src/settings-defaults.ts';

const ALL = [...EFFORTS];
const TITLES: Record<string, string> = { claude: 'Claude Code', codex: 'Codex' };

/** Each model as tool, id, name, family, version, and whether it is on the short list. */
const ROWS: [string, string, string, string, string, 'short' | 'more'][] = [
  ['claude', 'claude-fable-5-2', 'Fable 5.2', 'fable', '5.2', 'short'],
  ['claude', 'claude-opus-5-5', 'Opus 5.5', 'opus', '5.5', 'short'],
  ['claude', 'claude-sonnet-5-5', 'Sonnet 5.5', 'sonnet', '5.5', 'short'],
  ['claude', 'claude-haiku-5-5', 'Haiku 5.5', 'haiku', '5.5', 'short'],
  ['claude', 'claude-opus-5', 'Opus 5', 'opus', '5', 'more'],
  ['claude', 'claude-sonnet-5', 'Sonnet 5', 'sonnet', '5', 'more'],
  ['codex', 'gpt-6-luna', 'GPT-6-Luna', 'luna', '6', 'short'],
  ['codex', 'gpt-5.6-sol', 'GPT-5.6-Sol', 'sol', '5.6', 'short'],
  ['codex', 'gpt-5.6-luna', 'GPT-5.6-Luna', 'luna', '5.6', 'more'],
];

export const TOOL_MODELS: ToolModel[] = ROWS.map(([tool, id, name, family, version, list]) => ({
  tool,
  tool_title: TITLES[tool],
  id,
  name,
  family,
  version,
  efforts: ALL,
  default_effort: DEFAULTS.default_effort_claude as string,
  short: list === 'short',
}));

const idOf = (model: string) => model.trim().split('[')[0];
/** The listed model a name is: its id, or a claude family's short one. */
const listed = (id: string) => TOOL_MODELS.find((m) => m.id === id || (m.tool === 'claude' && m.short && m.family === id));

/** The tool a model is of: an id a list names, a claude family, or a claude id; null for none. */
export function toolOf(model: string): string | null {
  const id = idOf(model);
  const known = listed(id);
  if (known) return known.tool;
  return ['fable', 'mythos', 'opus', 'sonnet', 'haiku'].includes(id) || id.startsWith('claude-') ? 'claude' : null;
}

export type EffortDefaults = Pick<Settings['values'], 'default_effort_claude' | 'default_effort_codex'>;

/** Keep the agent's effort where supported or unknown, else try the configured tool default, then the model's own. */
export function effortFor(model: string, effort: string, defaults: EffortDefaults = DEFAULTS): string {
  const m = listed(idOf(model));
  if (!m || !m.efforts.length || m.efforts.includes(effort)) return effort;
  const configured = m.tool === 'codex' ? defaults.default_effort_codex : defaults.default_effort_claude;
  if (configured && m.efforts.includes(configured)) return configured;
  return EFFORTS.includes(m.default_effort) ? m.default_effort : effort;
}

/** The tools an agent may move to: each with a logged-in account, its own first. */
export function toolsOf(accounts: { vendor?: string; login_state: string }[], own: string): string[] {
  const tools = [...new Set(accounts.filter((a) => a.login_state === 'ok').map((a) => a.vendor ?? 'claude'))];
  return tools.sort((a, b) => Number(b === own) - Number(a === own));
}

/** Why setting.set refuses model for an agent of tool own that may use tools, or null; the tool it moves to otherwise. */
export function toolMove(model: string, own: string, tools: string[]): { refusal: string } | { to: string } {
  const to = toolOf(model);
  if (!to) return { refusal: `model '${model}' is not one Claude Code or Codex offers` };
  if (to !== own && !tools.includes(to))
    return {
      refusal: `${TITLES[to]} has no account this agent may run on (logged in, added by its owner, allowed by its workspace, not paused)`,
    };
  return { to };
}

const FAMILIES = ['fable', 'mythos', 'opus', 'sonnet', 'haiku'];

/** A tool's short list (all its models when none is short), most capable first: Claude Code's by family, any other's in list order. */
function tiers(tool: string): ToolModel[] {
  const all = TOOL_MODELS.filter((m) => m.tool === tool);
  const short = all.filter((m) => m.short);
  const out = short.length ? short : all;
  const rank = (m: ToolModel) => (FAMILIES.includes(m.family) ? FAMILIES.indexOf(m.family) : FAMILIES.length);
  return tool === 'claude' ? [...out].sort((a, b) => rank(a) - rank(b)) : out;
}

/** AgentOptions.move_models, as the Go daemon's MoveModel: for each of tools but own, the model at the place in its tiers that model
 * has in own's (the last when it has fewer, the first when model is not among own's), with the effort the move writes (effortFor). */
export function moveModels(
  agent: { own: string; model: string; effort: string },
  tools: string[],
  defaults: EffortDefaults,
): { tool: string; model: string; effort: string }[] {
  const { own, model, effort } = agent;
  const family = listed(idOf(model))?.family ?? idOf(model);
  const place = Math.max(
    0,
    tiers(own).findIndex((m) => m.family === family),
  );
  return tools
    .filter((t) => t !== own)
    .flatMap((tool) => {
      const theirs = tiers(tool);
      if (!theirs.length) return [];
      const pick = theirs[Math.min(place, theirs.length - 1)];
      return [{ tool, model: pick.id, effort: effortFor(pick.id, effort, defaults) }];
    });
}
