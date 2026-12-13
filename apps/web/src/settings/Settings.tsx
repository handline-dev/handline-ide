// Settings: over the whole app so the founder can focus on it, its sections in a menu by scope on the left (SettingsMenu); Back to app at
// the menu's top, or Escape, leaves.
import { useHello } from '@handline/app-react';
import { AnimatePresence, motion } from 'framer-motion';
import { useNameOf, useRead } from '@handline/app-data';
import { InCluster, useJoined } from '#src/connection/clusters.tsx';
import { GeneralTab } from '#src/settings/GeneralTab.tsx';
import { useEffect, useState } from 'react';
import { AgentDefaults } from '#src/settings/AgentDefaults.tsx';
import { DevicesTab } from '#src/settings/DevicesTab.tsx';
import { AccountsTab } from '#src/usage/AccountsTab.tsx';
import { PeopleTab } from '#src/settings/PeopleTab.tsx';
import { NotificationsTab } from '#src/settings/NotificationsTab.tsx';
import { OnboardingTab } from '#src/settings/OnboardingTab.tsx';
import { ProjectsTab } from '#src/settings/ProjectsTab.tsx';
import { SchedulesTab } from '#src/settings/Schedules.tsx';
import { CapturesTab } from '#src/settings/CapturesTab.tsx';
import { ToolsTab } from '#src/settings/ToolsTab.tsx';
import { SettingsMenu } from '#src/settings/SettingsMenu.tsx';
import { WorkspaceSettings } from '#src/settings/WorkspaceSettings.tsx';
import { AgentPage } from '#src/settings/AgentPage.tsx';
import { SettingsBar } from '#src/settings/SettingsBar.tsx';
import { Bot } from 'lucide-react';
import { usePersisted } from '#src/persist/kv.ts';
import { LayerDragStrip, useWindowLayer } from '#src/layout/windowLayer.tsx';
import { useBackCloses } from '#src/ui/backCloses.ts';
import { closeSettings, isSection, settingsTarget, useSettingsOpen, useSettingsOpening, type Section } from '#src/settings/open.ts';

export function Settings() {
  const open = useSettingsOpen();
  const opening = useSettingsOpening();
  useBackCloses(open, closeSettings);
  return (
    <AnimatePresence>
      {open && (
        <motion.div
          key="settings"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          transition={{ duration: 0.12 }}
          className="fixed inset-x-0 top-0 bottom-7 z-40 flex bg-bg"
        >
          <Frame key={opening} />
        </motion.div>
      )}
    </AnimatePresence>
  );
}

function Frame() {
  useWindowLayer({ drag: true });
  const [to] = useState(settingsTarget);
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
  const local = section === 'general' || section === 'notifications' || section === 'onboarding';
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && !e.defaultPrevented && closeSettings();
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);
  return (
    <div className="relative flex min-h-0 min-w-0 flex-1 flex-col">
      {/* Over the menu, not above it: its grey runs up to the window's top edge. */}
      <LayerDragStrip className="absolute left-0 top-0 w-56" />
      <div className="flex min-h-0 flex-1">
        <SettingsMenu section={section} ws={ws} agent={agent} go={go} cluster={cluster} setCluster={setCluster} />
        <div className="flex min-h-0 min-w-0 flex-1 flex-col">
          <div className="app-drag layer-drag flex h-10 shrink-0 items-center justify-between border-b border-border bg-surface px-4">
            <h1 className="text-sm font-medium text-fg">Settings</h1>
          </div>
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
              {section === 'projects' && owner && <ProjectsTab />}
              {section === 'devices' && <DevicesTab open={to.device} />}
              {section === 'people' && <PeopleTab />}
              {(section === 'workspace' || (section === 'agent' && !agent)) && <Workspace ws={ws} />}
              {section === 'agent' && !!agent && <AgentInSettings key={agent} agent={agent} ws={ws} back={() => go('workspace', ws)} />}
            </InCluster>
          </main>
        </div>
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
