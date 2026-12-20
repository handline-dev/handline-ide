// Settings' sections, its menu by scope (SettingsMenu) beside the one picked: over the whole app (Settings) or in a town window (SettingsWindow).
import { useHello } from '@handline/app-react';
import { useNameOf, useRead } from '@handline/app-data';
import { InCluster, useJoined } from '#src/connection/clusters.tsx';
import { GeneralTab } from '#src/settings/GeneralTab.tsx';
import { useState } from 'react';
import { AgentDefaults } from '#src/settings/AgentDefaults.tsx';
import { DevicesTab } from '#src/settings/DevicesTab.tsx';
import { SharingTab } from '#src/settings/SharingTab.tsx';
import { AccountsTab } from '#src/usage/AccountsTab.tsx';
import { PeopleTab } from '#src/settings/PeopleTab.tsx';
import { PermissionsTab } from '#src/settings/PermissionsTab.tsx';
import { NotificationsTab } from '#src/settings/NotificationsTab.tsx';
import { OnboardingTab } from '#src/settings/OnboardingTab.tsx';
import { SchedulesTab } from '#src/settings/Schedules.tsx';
import { CapturesTab } from '#src/settings/CapturesTab.tsx';
import { ToolsTab } from '#src/settings/ToolsTab.tsx';
import { SettingsMenu } from '#src/settings/SettingsMenu.tsx';
import { SettingsSelect } from '#src/settings/SettingsSelect.tsx';
import { WorkspaceSettings } from '#src/settings/WorkspaceSettings.tsx';
import { AgentPage } from '#src/settings/AgentPage.tsx';
import { SettingsBar } from '#src/settings/SettingsBar.tsx';
import { Bot } from 'lucide-react';
import { usePersisted } from '#src/persist/kv.ts';
import { isSection, type Section, type SettingsTarget } from '#src/settings/open.ts';

/** `inWindow`: in a town window's tab, with no Back to app, the menu a select at the top when the window is narrow. */
export function SettingsFrame({ to, inWindow = false }: { to: SettingsTarget; inWindow?: boolean }) {
  const [saved, save] = usePersisted<Section>('settings:section', 'general');
  const [savedWs, saveWs] = usePersisted<string>('settings:workspace', '');
  const [savedAgent, saveAgent] = usePersisted<string>('settings:agent', '');
  // A link's section wins until the menu is used.
  const [picked, pick] = useState(to.section);
  const [pickedWs, pickWs] = useState(to.workspace);
  const [pickedAgent, pickAgent] = useState(to.agent);
  const kept = picked ?? saved;
  const section = isSection(kept) ? kept : 'general';
  // Folders and agent defaults are an owner's; a member who reaches them by a kept section sees nothing there.
  const owner = useHello()?.role !== 'member';
  const ws = pickedWs ?? savedWs;
  const agent = pickedAgent ?? savedAgent;
  const go = (s: Section, w?: string, a?: string) => {
    pick(s);
    save(s);
    if (w !== undefined) {
      pickWs(w);
      saveWs(w);
    }
    if (a !== undefined) {
      pickAgent(a);
      saveAgent(a);
    }
  };
  // With several clusters, whose settings show; a cluster left meanwhile goes back to this Mac's. This app's sections are always this Mac's.
  const joined = useJoined();
  const [chosen, setCluster] = useState(to.cluster ?? '');
  const cluster = joined.some((j) => j.id === chosen) ? chosen : '';
  const menu = { section, ws, agent, go, cluster, setCluster };
  const local = section === 'general' || section === 'notifications' || section === 'permissions' || section === 'onboarding';
  return (
    <div className="flex min-h-0 min-w-0 flex-1 @max-[480px]:flex-col">
      <SettingsMenu {...menu} inWindow={inWindow} />
      {inWindow && <SettingsSelect {...menu} />}
      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        {!inWindow && (
          <div className="app-drag layer-drag flex h-10 shrink-0 items-center justify-between border-b border-border bg-surface px-4">
            <h1 className="text-sm font-medium text-fg">Settings</h1>
          </div>
        )}
        <main key={local ? '' : cluster} className="flex min-h-0 min-w-0 flex-1 flex-col overflow-y-auto pt-4">
          <InCluster id={local ? '' : cluster}>
            {section === 'general' && <GeneralTab />}
            {section === 'onboarding' && <OnboardingTab go={(s) => go(s)} />}
            {section === 'accounts' && <AccountsTab focus={to.account} />}
            {section === 'agents' && owner && <AgentDefaults lit={to.setting} showCaptures={() => go('captures')} />}
            {section === 'schedules' && <SchedulesTab />}
            {section === 'tools' && <ToolsTab />}
            {section === 'captures' && <CapturesTab />}
            {section === 'notifications' && <NotificationsTab />}
            {section === 'permissions' && <PermissionsTab />}
            {section === 'devices' && <DevicesTab open={to.device} />}
            {section === 'sharing' && <SharingTab />}
            {section === 'people' && <PeopleTab />}
            {(section === 'workspace' || (section === 'agent' && !agent)) && <Workspace ws={ws} />}
            {section === 'agent' && !!agent && <AgentInSettings key={agent} agent={agent} ws={ws} back={() => go('workspace', ws)} />}
          </InCluster>
        </main>
      </div>
    </div>
  );
}

function Workspace({ ws }: { ws: string }) {
  const list = useRead('workspaces.list', {}).data;
  const name = list?.workspaces.find((w) => w.key === ws)?.name;
  if (!list) return null;
  return name ? <WorkspaceSettings key={ws} ws={ws} name={name} /> : <p className="p-6 text-sm text-muted">Workspace removed</p>;
}

function AgentInSettings({ agent, ws, back }: { agent: string; ws: string; back: () => void }) {
  const nameOf = useNameOf(ws);
  const wsName = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.key === ws)?.name ?? ws;
  return (
    <AgentPage
      agent={agent}
      bar={<SettingsBar title={nameOf(agent)} icon={<Bot size={16} className="shrink-0 text-muted" />} back={back} backTo={wsName} />}
    />
  );
}
