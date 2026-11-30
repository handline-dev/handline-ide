// The model every subagent runs on: for every agent (settings.set), or one agent's own (agent.set), whose Default follows every agent's.
import { useAgentDetail, useRead, useSettings, useWrite, why } from '@handline/app-data';
import { Setting } from '#src/settings/Meter.tsx';
import { Select } from '#src/ui/Field.tsx';
import { toast } from '#src/ui/toast.tsx';

const INHERIT = 'inherit';
const DEFAULT = 'default';
const TITLE = 'Subagent model';
const NOTE = 'Running agents take a change at their next start.';

const word = (v: string) => (v === INHERIT ? 'Same as the agent' : v);
const failed = { onError: (e: unknown) => toast(`Did not change it: ${why(e) || 'try again'}`, { tone: 'warning' }) };

export function SubagentModel({ agent }: { agent?: string }) {
  return agent ? <Own agent={agent} /> : <Shared />;
}

function Shared() {
  const shared = useShared();
  const models = useModels();
  const save = useWrite('settings.set');
  if (shared === undefined) return null;
  return (
    <Chooser
      value={shared}
      options={[INHERIT, ...models].map((v) => [v, word(v)])}
      busy={save.isPending}
      pick={(v) => save.mutate({ changes: { subagent_model: v } }, failed)}
    />
  );
}

function Own({ agent }: { agent: string }) {
  const own = useAgentDetail(agent).data?.settings?.subagent_model;
  const shared = useShared();
  const models = useModels();
  const save = useWrite('agent.set', agent);
  if (own === undefined || shared === undefined) return null;
  return (
    <Chooser
      value={own}
      options={[[DEFAULT, `Default · ${word(shared)}`], ...[INHERIT, ...models].map((v): [string, string] => [v, word(v)])]}
      busy={save.isPending}
      pick={(v) => save.mutate({ agent, values: { subagent_model: v } }, failed)}
    />
  );
}

const useShared = () => useSettings().data?.values.subagent_model;
const useModels = () => useRead('agent.options', {}).data?.models ?? [];

function Chooser(p: { value: string; options: [string, string][]; busy: boolean; pick: (v: string) => void }) {
  const options = p.options.some(([v]) => v === p.value) ? p.options : [...p.options, [p.value, word(p.value)] as [string, string]];
  return (
    <Setting title={TITLE} note={NOTE}>
      <div className="w-44">
        <Select aria-label={TITLE} value={p.value} disabled={p.busy} onChange={(e) => p.pick(e.target.value)}>
          {options.map(([v, label]) => (
            <option key={v} value={v}>
              {label}
            </option>
          ))}
        </Select>
      </div>
    </Setting>
  );
}
