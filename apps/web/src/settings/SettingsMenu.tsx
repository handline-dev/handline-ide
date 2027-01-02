// Settings' menu by scope: You; This app; the cluster (its picker is the group's head, and applies to Workspaces too); Workspaces, one row per workspace
// with its agent count, its agents under the one open.
import { useAgents, useDirectory, useNameOf, useServes } from '@handline/app-data';
import { useHello } from '@handline/app-react';
import {
  ArrowLeft,
  Bell,
  Bot,
  Box,
  Database,
  KeyRound,
  ListChecks,
  Monitor,
  Search,
  Server,
  ShieldCheck,
  User,
  UsersRound,
} from 'lucide-react';
import type { ReactNode } from 'react';
import { keyLabel, keysOf } from '@handline/app-core/shared';
import { useShortcut } from '#src/ui/shortcut.ts';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { openPalette } from '#src/palette/store.ts';
import { ClusterPicker } from '#src/settings/ClusterPicker.tsx';
import { closeSettings, type Section } from '#src/settings/open.ts';
import { InCluster } from '#src/connection/clusters.tsx';
import { CONTROLS_STRIP } from '#src/ui/layers.tsx';
import { useOnboarding } from '#src/onboarding/data/progress.ts';
import { useAlone } from '#src/settings/data/devices.ts';
import { useMacGrants } from '#src/settings/data/macGrants.ts';
import { useAccountSignInEnded } from '#src/settings/data/signIn.ts';

const MENU: Partial<Record<Section, { word: string; icon: ReactNode }>> = {
  general: { word: 'General', icon: <Monitor size={14} /> },
  notifications: { word: 'Notifications', icon: <Bell size={14} /> },
  permissions: { word: 'Permissions', icon: <ShieldCheck size={14} /> },
  onboarding: { word: 'Onboarding', icon: <ListChecks size={14} /> },
  account: { word: 'Account', icon: <User size={14} /> },
  people: { word: 'People', icon: <UsersRound size={14} /> },
  devices: { word: 'Devices', icon: <Server size={14} /> },
  data: { word: 'Data', icon: <Database size={14} /> },
  accounts: { word: 'AI accounts', icon: <KeyRound size={14} /> },
  agents: { word: 'Agent defaults', icon: <Bot size={14} /> },
};

/** A section's name, as the menu or Cmd-K says it. */
export const sectionWord = (s: Section) => MENU[s]?.word ?? s[0].toUpperCase() + s.slice(1);

const FIND_KEY = keysOf('settings.find').map((k) => keyLabel(k))[0] ?? '';
const ITEM = 'flex items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm';
const itemTone = (on: boolean) => (on ? 'bg-selected text-fg' : 'text-muted hover:bg-hover/30 hover:text-fg');
const HEAD = 'px-2 pb-1 text-xs text-muted';

export interface MenuProps {
  section: Section;
  ws: string;
  agent: string;
  go: (s: Section, ws?: string, agent?: string) => void;
  cluster: string;
  setCluster: (c: string) => void;
}

export function SettingsMenu({ section, ws, agent, go, cluster, setCluster, inWindow = false }: MenuProps & { inWindow?: boolean }) {
  const onboarding = useOnboarding();
  // A member gives work and lends machines; folders and agent defaults are an owner's.
  const owner = useHello()?.role !== 'member';
  const grants = useMacGrants();
  const alone = useAlone();
  const signInEnded = useAccountSignInEnded();
  const data = useServes('data.status').served;
  const item = (s: Section) => (
    <button
      key={s}
      type="button"
      aria-current={section === s ? 'page' : undefined}
      onClick={() => go(s)}
      className={`${ITEM} ${itemTone(section === s)}`}
    >
      {MENU[s]!.icon}
      <span className="flex-1">{MENU[s]!.word}</span>
      {s === 'onboarding' && (
        <span className="text-xs tabular-nums text-muted">
          {onboarding.doneCount}/{onboarding.total}
        </span>
      )}
      {s === 'permissions' && <Dot says={grants.missing.length > 0 ? 'Some off' : undefined} />}
      {s === 'account' && <Dot says={signInEnded ? 'Sign-in ended' : undefined} />}
    </button>
  );
  return (
    <nav
      aria-label="Settings"
      className={`flex shrink-0 flex-col border-r border-border bg-surface ${inWindow ? 'w-48 @max-[480px]:hidden' : 'w-56'}`}
      // The window buttons' strip stays outside the scroll area, so a scrolled row never goes under them.
      style={inWindow ? undefined : { paddingTop: `calc(${CONTROLS_STRIP} + 6px)` }}
    >
      <ScrollFade className={`flex min-h-0 flex-1 flex-col gap-0.5 px-2 pb-3 ${inWindow ? 'pt-3' : ''}`}>
        {!inWindow && (
          <button type="button" onClick={closeSettings} className={`mb-2 ${ITEM} text-muted hover:bg-hover/30 hover:text-fg`}>
            <ArrowLeft size={14} />
            Back to app
          </button>
        )}
        {!inWindow && <FindSettings />}
        <div className={HEAD}>You</div>
        {item('account')}
        {item('accounts')}
        <div className="mt-3 border-t border-border pt-3" />
        <div className={HEAD}>This app</div>
        {item('general')}
        {item('notifications')}
        {(grants.shown || grants.reading) && item('permissions')}
        {onboarding.loaded && (!onboarding.allDone || onboarding.bringShown) && item('onboarding')}
        <div className="mt-3 border-t border-border pt-3" />
        {!alone && <ClusterPicker value={cluster} onChange={setCluster} />}
        {item('people')}
        {item('devices')}
        {data && item('data')}
        {owner && item('agents')}
        <div className="mt-3 border-t border-border pt-3" />
        <div className={HEAD}>Workspaces</div>
        <InCluster id={cluster}>
          <Workspaces
            open={section === 'workspace' || section === 'agent' ? ws : ''}
            agent={section === 'agent' ? agent : ''}
            go={(w, a) => (a ? go('agent', w, a) : go('workspace', w))}
          />
        </InCluster>
      </ScrollFade>
    </nav>
  );
}

/** A menu row's red dot, drawn while it has something to say. */
const Dot = ({ says }: { says: string | undefined }) => (
  <span aria-label={says} className={`size-1.5 rounded-full ${says ? 'bg-danger' : ''}`} />
);

/** The box under Back to app: it opens the palette, which finds each setting and jumps to its row. Cmd-F does the same while Settings is up. */
function FindSettings() {
  useShortcut('settings.find', openPalette, { overCover: true });
  return (
    <button
      type="button"
      onClick={openPalette}
      className="mb-2 flex items-center gap-2 rounded-md border border-border px-2 py-1.5 text-left text-sm text-muted hover:text-fg"
    >
      <Search size={14} />
      <span className="flex-1">Search settings</span>
      <span className="text-xs">{FIND_KEY}</span>
    </button>
  );
}

function Workspaces({ open, agent, go }: { open: string; agent: string; go: (ws: string, agent?: string) => void }) {
  const list = useDirectory().workspaces;
  const agents = useAgents().data?.agents ?? [];
  return (
    <>
      {list.map((w) => {
        const mine = agents.filter((a) => a.workspace === w.key);
        return (
          <div key={w.key} className="flex flex-col gap-0.5">
            <button
              type="button"
              aria-current={open === w.key && !agent ? 'page' : undefined}
              onClick={() => go(w.key)}
              className={`${ITEM} ${itemTone(open === w.key && !agent)}`}
            >
              <Box size={14} />
              <span className="min-w-0 flex-1 truncate">{w.name}</span>
              <span className="text-xs tabular-nums text-muted">{mine.length}</span>
            </button>
            {open === w.key &&
              mine.map((a) => <AgentItem key={a.key} agent={a.key} ws={w.key} on={agent === a.key} open={() => go(w.key, a.key)} />)}
          </div>
        );
      })}
    </>
  );
}

/** An agent under its open workspace: opens its page here. */
function AgentItem({ agent, ws, on, open }: { agent: string; ws: string; on: boolean; open: () => void }) {
  const nameOf = useNameOf(ws);
  return (
    <button type="button" aria-current={on ? 'page' : undefined} onClick={open} className={`${ITEM} pl-7 ${itemTone(on)}`}>
      <Bot size={14} />
      <span className="min-w-0 flex-1 truncate">{nameOf(agent)}</span>
    </button>
  );
}
