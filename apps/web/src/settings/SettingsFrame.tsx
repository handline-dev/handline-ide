// Settings' sections, its menu by scope (SettingsMenu) beside the one picked: over the whole app (Settings) or in a town window (SettingsWindow).
import { useHello } from '@handline/app-react';
import { useNameOf, useRead } from '@handline/app-data';
import { InCluster, useJoined, useOnline } from '#src/connection/clusters.tsx';
import { GeneralTab } from '#src/settings/GeneralTab.tsx';
import { AgentDefaults } from '#src/settings/AgentDefaults.tsx';
import { DevicesTab } from '#src/settings/DevicesTab.tsx';
import { AccountPage } from '#src/settings/AccountPage.tsx';
import { DataTab } from '#src/settings/DataTab.tsx';
import { PeopleTab } from '#src/settings/PeopleTab.tsx';
import { AccountsTab } from '#src/usage/AccountsTab.tsx';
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
import { OfflineCluster } from '#src/settings/OfflineCluster.tsx';
import type { Section, SettingsTarget } from '#src/settings/open.ts';
import { useSettingsSteps } from '#src/settings/steps.ts';

/** Sections that are this Mac's and the person's, whichever cluster is picked. */
const THIS_MAC: Section[] = ['account', 'general', 'notifications', 'permissions', 'onboarding'];

/** `to`: where the last link led, `opening` its count. `inWindow`: in a town window's tab, with no Back to app, the menu a select at the
 *  top when the window is narrow. */
export function SettingsFrame({ to, opening, inWindow = false }: { to: SettingsTarget; opening: number; inWindow?: boolean }) {
  const { place, go: goTo, closeDevice } = useSettingsSteps({ to, opening, inWindow });
  const { section, workspace: ws, agent } = place;
  // Folders and agent defaults are an owner's; a member who reaches them by a kept section sees nothing there.
  const owner = useHello()?.role !== 'member';
  const go = (s: Section, w?: string, a?: string) =>
    goTo({ section: s, ...(w !== undefined && { workspace: w }), ...(a !== undefined && { agent: a }) });
  // With several clusters, whose settings show; a cluster left meanwhile goes back to this Mac's. This app's sections are always this Mac's.
  const joined = useJoined();
  const cluster = joined.some((j) => j.id === place.cluster) ? place.cluster : '';
  const setCluster = (c: string) => goTo({ cluster: c });
  const picked = joined.find((j) => j.id === cluster);
  const online = useOnline(picked);
  const offline = picked && !online ? picked : undefined;
  const menu = { section, ws, agent, go, cluster, setCluster };
  const local = THIS_MAC.includes(section);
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
        <main key={`${opening}:${local ? '' : cluster}`} className="flex min-h-0 min-w-0 flex-1 flex-col overflow-y-auto bg-surface pt-4">
          <InCluster id={local ? '' : cluster}>
            {!local && offline ? (
              <OfflineCluster cluster={offline} />
            ) : (
              <>
                {section === 'general' && <GeneralTab />}
                {section === 'onboarding' && <OnboardingTab go={(s) => go(s)} />}
                {section === 'accounts' && <AccountsTab focus={to.account} />}
                {section === 'agents' && owner && <AgentDefaults lit={to.setting} showCaptures={() => go('captures')} />}
                {section === 'schedules' && <SchedulesTab />}
                {section === 'tools' && <ToolsTab />}
                {section === 'captures' && <CapturesTab />}
                {section === 'notifications' && <NotificationsTab />}
                {section === 'permissions' && <PermissionsTab />}
                {section === 'devices' && (
                  <DevicesTab
                    lit={place.device === to.device ? to.setting : undefined}
                    open={place.device}
                    setOpen={(device) => goTo({ device })}
                    close={() => closeDevice(place.device)}
                  />
                )}
                {section === 'data' && <DataTab />}
                {section === 'account' && <AccountPage />}
                {section === 'people' && <PeopleTab />}
                {(section === 'workspace' || (section === 'agent' && !agent)) && <Workspace ws={ws} />}
                {section === 'agent' && !!agent && <AgentInSettings key={agent} agent={agent} ws={ws} back={() => go('workspace', ws)} />}
              </>
            )}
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
