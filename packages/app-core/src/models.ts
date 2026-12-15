// The models of a model menu: which tools it shows, each tool's short list and the rest, and how a model is said. Pure.
import type { AgentOptions } from '@handline/client';

export type ToolModel = AgentOptions['tool_models'][number];
export type ToolGroup = { tool: string; title: string; short: ToolModel[]; more: ToolModel[] };

/** A model id without its context suffix: `opus[1m]` is opus. */
const bare = (model: string) => model.trim().split('[')[0];

/** A model as its family and version: `claude-opus-5-5` is opus 5.5; one whose id names neither is said as it is. */
export function modelParts(model: string, listed?: ToolModel): { name: string; version: string } {
  const id = bare(model);
  if (listed?.tool === 'claude') return { name: listed.family, version: listed.version };
  const said = /^claude-(?<family>[a-z]+)-(?<version>\d+(?:-\d{1,2})?)(?:-|$)/.exec(id)?.groups;
  return said ? { name: said.family, version: said.version.replace('-', '.') } : { name: id, version: '' };
}

/** modelParts as words: opus 5.5. */
export function modelWord(model: string, listed?: ToolModel): string {
  const { name, version } = modelParts(model, listed);
  return version ? `${name} ${version}` : name;
}

/** The listed model `model` names: by its id, or a claude family, which is the family's short model. */
export function listedModel(models: readonly ToolModel[], model: string): ToolModel | undefined {
  const id = bare(model);
  return models.find((m) => m.id === id) ?? models.find((m) => m.tool === 'claude' && m.short && m.family === id);
}

/** The tool `model` runs in: its list's, else claude for a name only claude takes. The daemon gives claude no other name, so any other is a
 * codex model its list hides or does not hold yet. */
export const toolOfModel = (models: readonly ToolModel[], model: string): string =>
  listedModel(models, model)?.tool ?? (/^(claude-|(fable|mythos|opus|sonnet|haiku)$)/.test(bare(model)) ? 'claude' : 'codex');

/** The menu's groups: the tools the agent may move to, its own alone when it may move to none. A current model no list holds joins its own
 * tool's rest, taking `efforts`, so the menu always marks what runs. */
export function modelGroups({
  models,
  tools,
  own,
  model,
  efforts,
}: {
  models: readonly ToolModel[];
  tools: readonly string[];
  own: string;
  model: string | null;
  efforts: readonly string[];
}): ToolGroup[] {
  const shown = tools.length ? tools : [own];
  const unlisted = model && !listedModel(models, model) ? model : null;
  return [...new Set(models.map((m) => m.tool))].flatMap((tool) => {
    if (!shown.includes(tool)) return [];
    const of = models.filter((m) => m.tool === tool);
    const more = of.filter((m) => !m.short);
    if (unlisted && tool === own)
      more.push({ ...of[0], id: unlisted, name: '', ...familyOf(unlisted), efforts: [...efforts], short: false });
    return [{ tool, title: of[0].tool_title, short: of.filter((m) => m.short), more }];
  });
}

const familyOf = (model: string) => {
  const { name, version } = modelParts(model);
  return { family: name, version };
};

/** Whether a model's tool is said beside it: the agent may use more than one, or runs or lists one it may not use now. */
export const saysTool = (tools: readonly string[], used: readonly (string | undefined)[]): boolean =>
  new Set([...tools, ...used.filter((t) => t !== undefined)]).size > 1;
