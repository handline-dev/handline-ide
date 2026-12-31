// The places the palette goes to, from what the app's navigation already knows: the pages, the settings' sections and rows, the agents
// and the workspaces of this Mac.
import { byWorkspace } from '@handline/app-core/shared';
import { useAgents, useDirectory, useNameOf, useNav, useRead } from '@handline/app-data';
import { Building2, CodeXml, Settings2 } from 'lucide-react';
import type { ReactNode } from 'react';
import { setAppMode, useInTown } from '#src/layout/appMode.ts';
import { inSavedOrder } from '@handline/app-core/shared';
import { chatOf, iconOf, labelOf, workspaceOf } from '#src/layout/kinds.tsx';
import { goAgent, goPage } from '#src/layout/openTab.tsx';
import { openSettings, SECTIONS } from '#src/settings/open.ts';
import { isAgentDefault } from '#src/settings/AgentDefaults.tsx';
import { sectionWord } from '#src/settings/SettingsMenu.tsx';

/** One row of the palette that opens something. `opens`: the tab it is, for a new tab or one beside (null: it opens no tab);
 * `here`: what a plain Enter or click does, the focused tab going there as it does from the sidebar. */
export type Entry = {
  key: string;
  icon: ReactNode;
  label: ReactNode;
  /** Said after the label, muted: whose it is, what kind of thing. */
  hint?: string;
  /** A second line: the words found. */
  note?: ReactNode;
  opens: string | null;
  here: () => void;
  /** The palette stays open after it: a row that changes what the palette lists. */
  stays?: boolean;
  /** Runs after any open: bringing a comment into view once its task is drawn. */
  then?: () => void;
};
/** A place also answers to its other words: a workspace's name beside its agent. `kind` names the heading it is found under. */
export type Place = Entry & { label: string; words?: string; kind?: 'agent' | 'workspace' };

/** A tab as an entry: the focused tab goes to it. */
export function tabEntry(opens: string, nameOf: (key: string) => string): Place {
  const label = labelOf(opens, nameOf);
  return { key: opens, icon: iconOf(opens), label, opens, here: () => goPage(opens, label) };
}

/** The pages, as the sidebar and the status row open them; Settings covers the app and is no tab. */
const PAGES: { kind: string; tab: boolean }[] = [
  { kind: 'tasks', tab: true },
  { kind: 'requests', tab: true },
  { kind: 'unread', tab: true },
  { kind: 'usage', tab: true },
  { kind: 'preferences', tab: false },
  { kind: 'help', tab: true },
];

export function usePages(): Place[] {
  const town = useInTown();
  const pages = PAGES.map(({ kind, tab }): Place => {
    const label = labelOf(kind);
    return { key: `page:${kind}`, icon: iconOf(kind), label, opens: tab ? kind : null, here: () => goPage(kind, label) };
  });
  // The bottom bar's mode switch, as a place: the other mode.
  const other: Place = town
    ? { key: 'mode:ide', icon: <CodeXml size={14} />, label: 'Switch to IDE', words: 'mode', opens: null, here: () => setAppMode('ide') }
    : {
        key: 'mode:town',
        icon: <Building2 size={14} />,
        label: 'Switch to Town',
        words: 'mode',
        opens: null,
        here: () => setAppMode('town'),
      };
  return [...pages, other];
}

/** Every place, in the order equals are listed: the pages, the agents as the sidebar orders them, the workspaces, the settings' sections. */
export function usePlaces(): Place[] {
  const dir = useDirectory();
  const nameOf = useNameOf();
  const order = useNav().nav.order;
  const pages = usePages();
  const groups = byWorkspace(dir, inSavedOrder(useAgents().data?.agents ?? [], order));
  const agents: Place[] = groups.flatMap(({ workspace, agents: inIt }) =>
    inIt.map((a) => ({
      key: `agent:${a.key}`,
      kind: 'agent' as const,
      icon: iconOf('chat'),
      label: a.name,
      hint: workspace?.name,
      words: workspace?.name,
      opens: chatOf(a.key),
      here: () => goAgent(a.key),
    })),
  );
  const workspaces: Place[] = dir.workspaces.map((w) => ({
    ...tabEntry(workspaceOf(w.key), nameOf),
    kind: 'workspace' as const,
    hint: 'Workspace',
  }));
  const settings: Place[] = SECTIONS.filter((section) => section !== 'workspace').map((section) => ({
    key: `settings:${section}`,
    icon: <Settings2 size={14} />,
    label: sectionWord(section),
    hint: 'Settings',
    words: 'settings',
    opens: null,
    here: () => openSettings({ section }),
  }));
  // Each setting a Settings page shows, opening it there scrolled to its row.
  const registry = useRead('settings.list', {}).data?.settings ?? [];
  const rows: Place[] = registry.filter(isAgentDefault).map((r) => ({
    key: `setting:${r.key}`,
    icon: <Settings2 size={14} />,
    label: r.label,
    hint: `Settings · ${r.group}`,
    words: `settings ${r.group}`,
    opens: null,
    here: () => openSettings({ section: 'agents', setting: r.key }),
  }));
  return [...pages, ...agents, ...workspaces, ...settings, ...rows];
}
