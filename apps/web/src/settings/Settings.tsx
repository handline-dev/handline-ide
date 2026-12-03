// Settings: over the whole app so the founder can focus on it, its sections in a menu on the left; Back at the menu's top, or Escape, leaves.
// The rest of legacy's Settings (saved answers, appearance) joins the menu as it is built.
import { AnimatePresence, motion } from 'framer-motion';
import {
  ArrowLeft,
  Bell,
  Bot,
  CalendarClock,
  Camera,
  FolderGit2,
  ListChecks,
  MonitorSmartphone,
  Settings2,
  UserRound,
  Wrench,
} from 'lucide-react';
import { InCluster, useJoined } from '#src/connection/clusters.tsx';
import { ClusterPicker } from '#src/settings/ClusterPicker.tsx';
import { GeneralTab } from '#src/settings/GeneralTab.tsx';
import { useEffect, useState, type ReactNode } from 'react';
import { AgentsTab } from '#src/settings/AgentsTab.tsx';
import { DevicesTab } from '#src/settings/DevicesTab.tsx';
import { AccountsTab } from '#src/usage/AccountsTab.tsx';
import { NotificationsTab } from '#src/settings/NotificationsTab.tsx';
import { OnboardingTab } from '#src/settings/OnboardingTab.tsx';
import { ProjectsTab } from '#src/settings/ProjectsTab.tsx';
import { SchedulesTab } from '#src/settings/Schedules.tsx';
import { CapturesTab } from '#src/settings/CapturesTab.tsx';
import { ToolsTab } from '#src/settings/ToolsTab.tsx';
import { useOnboarding } from '#src/onboarding/data/progress.ts';
import { usePersisted } from '#src/persist/kv.ts';
import { CONTROLS_STRIP, LayerDragStrip, useWindowLayer } from '#src/layout/windowLayer.tsx';
import { useBackCloses } from '#src/ui/backCloses.ts';
import { closeSettings, isSection, settingsTarget, useSettingsOpen, type Section } from '#src/settings/open.ts';

/** The menu's groups: the setup first, then the details of each part, then the devices. */
const GROUPS: Section[][] = [
  ['general', 'onboarding'],
  ['accounts', 'agents', 'schedules', 'tools', 'captures', 'notifications', 'projects'],
  ['devices'],
];
const MENU: Record<Section, { word: string; icon: ReactNode }> = {
  general: { word: 'General', icon: <Settings2 size={14} /> },
  onboarding: { word: 'Onboarding', icon: <ListChecks size={14} /> },
  accounts: { word: 'Accounts', icon: <UserRound size={14} /> },
  agents: { word: 'Agents', icon: <Bot size={14} /> },
  schedules: { word: 'Schedules', icon: <CalendarClock size={14} /> },
  tools: { word: 'Tools', icon: <Wrench size={14} /> },
  captures: { word: 'Captures', icon: <Camera size={14} /> },
  notifications: { word: 'Notifications', icon: <Bell size={14} /> },
  projects: { word: 'Projects', icon: <FolderGit2 size={14} /> },
  devices: { word: 'Devices', icon: <MonitorSmartphone size={14} /> },
};

export function Settings() {
  const open = useSettingsOpen();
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
          <Frame />
        </motion.div>
      )}
    </AnimatePresence>
  );
}

function Frame() {
  useWindowLayer({ drag: true });
  const [to] = useState(settingsTarget);
  const [saved, save] = usePersisted<Section>('settings:section', 'onboarding');
  // A link's section wins until the menu is used.
  const [picked, pick] = useState(to.section);
  const kept = picked ?? saved;
  const section = isSection(kept) ? kept : 'onboarding';
  const onboarding = useOnboarding();
  const setSection = (s: Section) => {
    pick(s);
    save(s);
  };
  // With several clusters, whose settings show; a cluster left meanwhile goes back to this Mac's.
  const joined = useJoined();
  const [chosen, setCluster] = useState(to.cluster ?? '');
  const cluster = joined.some((j) => j.id === chosen) ? chosen : '';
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
        <nav
          aria-label="Settings"
          className="flex w-56 shrink-0 flex-col gap-0.5 border-r border-border bg-surface px-2"
          style={{ paddingTop: `calc(${CONTROLS_STRIP} + 6px)` }}
        >
          {/* Where the sidebar's top was, as Linear and Mattermost do it: out from the corner you came in by. */}
          <button
            type="button"
            onClick={closeSettings}
            className="mb-4 flex items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm text-muted hover:bg-hover/30 hover:text-fg"
          >
            <ArrowLeft size={14} />
            Back to app
          </button>
          {joined.length > 0 ? (
            <ClusterPicker value={cluster} onChange={setCluster} />
          ) : (
            <div className="px-2 pb-2 text-xs text-muted">Settings</div>
          )}
          {GROUPS.map((group, i) => (
            <div key={group[0]} className={`flex flex-col gap-0.5 ${i ? 'mt-3 border-t border-border pt-3' : ''}`}>
              {group.map((s) => (
                <button
                  key={s}
                  type="button"
                  aria-current={section === s ? 'page' : undefined}
                  onClick={() => setSection(s)}
                  className={`flex items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm ${
                    section === s ? 'bg-selected text-fg' : 'text-muted hover:bg-hover/30 hover:text-fg'
                  }`}
                >
                  {MENU[s].icon}
                  <span className="flex-1">{MENU[s].word}</span>
                  {s === 'onboarding' && onboarding.loaded && !onboarding.allDone && (
                    <span className="rounded-full bg-surface px-1.5 text-xs tabular-nums text-muted">
                      {onboarding.doneCount}/{onboarding.total}
                    </span>
                  )}
                </button>
              ))}
            </div>
          ))}
        </nav>
        <div className="flex min-h-0 min-w-0 flex-1 flex-col">
          {/* Empty tab bar, matching the app's. */}
          <LayerDragStrip height="40px" className="shrink-0 border-b border-border bg-surface" />
          <main key={cluster} className="flex min-h-0 min-w-0 flex-1 flex-col overflow-y-auto pt-4">
            <InCluster id={cluster}>
              {section === 'general' && <GeneralTab />}
              {section === 'onboarding' && <OnboardingTab go={setSection} />}
              {section === 'accounts' && <AccountsTab focus={to.account} />}
              {section === 'agents' && <AgentsTab />}
              {section === 'schedules' && <SchedulesTab />}
              {section === 'tools' && <ToolsTab />}
              {section === 'captures' && <CapturesTab />}
              {section === 'notifications' && <NotificationsTab />}
              {section === 'projects' && <ProjectsTab />}
              {section === 'devices' && <DevicesTab open={to.device} />}
            </InCluster>
          </main>
        </div>
      </div>
    </div>
  );
}
