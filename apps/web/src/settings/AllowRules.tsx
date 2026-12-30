// Settings > Agents > an agent: the exact commands the founder always allows it, each with Remove (from its next fresh session).
import { ruleText, useRead, useWrite } from '@handline/app-data';
import { CircleCheck, X } from 'lucide-react';
import { day } from '@handline/app-core/shared';
import { Block } from '#src/settings/Meter.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { uuid } from '#src/ui/uuid.ts';

/** Nothing until the agent has one; then the list, each row's x removing it. */
export function AllowRules({ agent }: { agent: string }) {
  const rules = useRead('access.list', { agent }).data?.rules ?? [];
  const remove = useWrite('access.rule_remove', agent);
  if (!rules.length) return null;
  return (
    <Block icon={<CircleCheck size={16} />} title="Always allowed" note="Run without asking">
      <ul className="flex flex-col">
        {rules.map((r) => {
          const removeRule = () => remove.mutate({ agent, rule: r.rule, request_id: uuid() });
          return (
            <li key={r.rule} className="flex items-center gap-3 border-t border-border px-4 py-2.5 first:border-t-0">
              <code className="min-w-0 truncate font-mono text-sm text-fg">{ruleText(r.rule)}</code>
              <span className="shrink-0 text-xs text-muted">{day(r.at)}</span>
              <IconButton label={`Stop always allowing ${ruleText(r.rule)}`} disabled={remove.isPending} onClick={removeRule}>
                <X size={14} />
              </IconButton>
              <span className="flex-1" />
            </li>
          );
        })}
      </ul>
    </Block>
  );
}
