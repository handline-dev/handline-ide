// A narrow town window's Settings menu: the same sections by scope in one select at the top, the cluster picker beside it.
import { useDirectory, useNameOf, useServes } from '@handline/app-data';
import { useHello } from '@handline/app-react';
import { ChevronDown } from 'lucide-react';
import { InCluster } from '#src/connection/clusters.tsx';
import { ClusterPicker } from '#src/settings/ClusterPicker.tsx';
import { sectionWord, type MenuProps } from '#src/settings/SettingsMenu.tsx';
import { isSection } from '#src/settings/open.ts';
import { useOnboarding } from '#src/onboarding/data/progress.ts';
import { useMacGrants } from '#src/settings/data/macGrants.ts';

export function SettingsSelect(props: MenuProps) {
  return (
    <div className="hidden shrink-0 items-start gap-2 border-b border-border bg-surface px-3 pt-2 @max-[480px]:flex">
      <div className="min-w-0 flex-1">
        <InCluster id={props.cluster}>
          <Picker {...props} />
        </InCluster>
      </div>
      <div className="w-40 shrink-0">
        <ClusterPicker value={props.cluster} onChange={props.setCluster} />
      </div>
    </div>
  );
}

const Group = ({ label, sections }: { label: string; sections: string[] }) => (
  <optgroup label={label}>
    {sections.map((s) => (
      <option key={s} value={s}>
        {isSection(s) ? sectionWord(s) : s}
      </option>
    ))}
  </optgroup>
);

function Picker({ section, ws, agent, go }: MenuProps) {
  const onboarding = useOnboarding();
  const owner = useHello()?.role !== 'member';
  const grants = useMacGrants();
  const data = useServes('data.status').served;
  const workspaces = useDirectory().workspaces;
  const nameOf = useNameOf(ws);
  // A workspace is `ws:<key>`; an agent of it, which only its menu row opens, keeps its own entry while shown.
  const value = section === 'agent' && agent ? 'agent' : section === 'workspace' || section === 'agent' ? `ws:${ws}` : section;
  const pick = (v: string) => {
    if (v.startsWith('ws:')) go('workspace', v.slice(3));
    else if (isSection(v) && v !== 'agent') go(v);
  };
  return (
    <div className="relative pb-2">
      <select
        aria-label="Settings section"
        value={value}
        onChange={(e) => pick(e.target.value)}
        className="h-8 w-full appearance-none rounded-md border border-border bg-bg pl-2 pr-7 text-sm text-fg"
      >
        <Group label="You" sections={['account', 'accounts']} />
        <Group
          label="This app"
          sections={[
            'general',
            'notifications',
            ...(grants.shown ? ['permissions'] : []),
            ...(onboarding.loaded && (!onboarding.allDone || onboarding.bringShown) ? ['onboarding'] : []),
          ]}
        />
        <Group label="Cluster" sections={['people', 'devices', ...(data ? ['data'] : []), ...(owner ? ['agents'] : [])]} />
        <optgroup label="Workspaces">
          {workspaces.map((w) => (
            <option key={w.key} value={`ws:${w.key}`}>
              {w.name}
            </option>
          ))}
          {value === 'agent' && <option value="agent">{nameOf(agent)}</option>}
        </optgroup>
      </select>
      <ChevronDown size={14} className="pointer-events-none absolute right-2 top-2 text-muted" />
    </div>
  );
}
