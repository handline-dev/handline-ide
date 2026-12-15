// Settings' Model: the chip menu's list of models, opened from a field.
import { listedModel, modelGroups, modelWord, saysTool, toolOfModel } from '@handline/app-core/shared';
import { EFFORTS, useAgentOptions } from '@handline/app-data';
import { ChevronDown } from 'lucide-react';
import { ModelItems } from '#src/models/ModelItems.tsx';
import { control } from '#src/ui/Field.tsx';
import { Menu } from '#src/ui/Menu.tsx';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';

/** `agent`: whose model it is, so the tools are those it may move to; without one, the model is the default for new Claude Code agents. */
export function ModelSelect({
  label,
  agent,
  value,
  disabled,
  onPick,
}: {
  label: string;
  agent?: string;
  value: string;
  disabled: boolean;
  onPick: (model: string) => void;
}) {
  const options = useAgentOptions(agent);
  const models = options.data?.tool_models ?? [];
  const tools = options.data?.tools ?? [];
  const listed = listedModel(models, value);
  const own = value ? toolOfModel(models, value) : 'claude';
  const groups = modelGroups({ models, tools, own, model: value || null, efforts: EFFORTS });
  return (
    <div className="w-40">
      <Menu
        trigger={
          <button
            type="button"
            aria-label={label}
            disabled={disabled || !options.data}
            className={`${control} flex items-center gap-1.5 text-left`}
          >
            {saysTool(tools, [own]) && <ToolLogo tool={own} size={14} />}
            <span className="min-w-0 flex-1 truncate">{value ? modelWord(value, listed) : 'None'}</span>
            <ChevronDown size={14} className="shrink-0 text-muted" />
          </button>
        }
      >
        <ModelItems groups={groups} current={listed?.id ?? value} onPick={(m) => onPick(m.id)} />
      </Menu>
    </div>
  );
}
