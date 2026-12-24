// A workspace's actions, the same wherever it is named: the sidebar's heading (right-click, or its … button) and its page's header.
import type { HeldWorktree } from '@handline/app-core/shared';
import { heldWords } from '@handline/app-core/shared';
import { classify, sentence, useAgents, useRead, useWrite } from '@handline/app-data';
import { Ellipsis, GitBranch, Pencil, Plus, Settings, Shapes, Trash2 } from 'lucide-react';
import { createContext, useContext, type MouseEvent, type ReactNode } from 'react';
import { asName, checkName } from '#src/newTeam.ts';
import { useTakenNames } from '#src/workspace/NameStep.tsx';
import { openSettings } from '#src/settings/open.ts';
import { choose } from '#src/ui/choose.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { ContextMenu, Menu, MenuItem, MenuSeparator } from '#src/ui/Menu.tsx';
import { confirm, prompt } from '#src/ui/modal.tsx';
import { toast } from '#src/ui/toast.tsx';
import { OpenItems, useOpenable } from '#src/layout/openable.tsx';
import { workspaceOf } from '#src/layout/kinds.tsx';
import { askIcon } from '#src/workspace/IconPicker.tsx';
import { MoveTo } from '#src/workspace/MoveTo.tsx';

/** A workspace's delete answer for worktrees that hold work. */
type Answer = 'save' | 'force';

/** Work left in the team's worktrees: save it to branches or lose it; a workspace keeps none of its agents' worktrees. */
const askWorktrees = (name: string, held: HeldWorktree[], run: (a: Answer) => Promise<unknown>) =>
  choose<Answer>({
    title: `${name} has unsaved work`,
    description: heldWords(held),
    choices: [
      { value: 'force', label: 'Delete and lose the files', variant: 'danger' },
      { value: 'save', label: 'Save to branches, then delete', variant: 'primary', icon: <GitBranch />, autoFocus: true },
    ],
    run,
  });

const removed = (n: number) => (n === 1 ? 'Its agent is removed' : `Its ${n} agents are removed`);

/** Rename, Settings and Delete of the workspace `ws`: each asks in a dialog, and a refusal says why there or in a toast. */
export function useWorkspaceActions(ws: string) {
  const name = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.key === ws)?.name ?? '';
  const all = (useAgents().data?.agents ?? []).filter((a) => a.workspace === ws);
  const agents = all.map((a) => a.key);
  const count = all.filter((a) => !a.hired_from).length;
  const taken = useTakenNames(ws);
  // Both are pressed in a dialog that says a refusal itself.
  const set = useWrite('workspace.set', undefined, { inline: true });
  const remove = useWrite('workspace.delete', undefined, { inline: true });
  const rename = () =>
    void prompt({
      title: 'Rename workspace',
      initial: name,
      submitText: 'Rename',
      icon: <Pencil size={14} />,
      shape: asName,
      check: (typed) => checkName(typed, taken).error || undefined,
      run: async (typed) => {
        const next = checkName(typed, taken).name;
        if (next !== name) await set.mutateAsync({ workspace: ws, name: next });
      },
    });
  const deleteWith = (worktree?: Answer) => remove.mutateAsync({ workspace: ws, ...(worktree ? { worktree } : {}) });
  // The buttons turn until the daemon answers; a refusal over worktrees that hold work asks next what to do with that work.
  const del = async () => {
    let held: HeldWorktree[] = [];
    const yes = await confirm({
      title: `Delete the ${name} workspace?`,
      message: `${removed(count)} with ${count === 1 ? 'its' : 'their'} worktrees · folder stays`,
      confirmText: 'Delete',
      icon: <Trash2 size={14} />,
      danger: true,
      held: { agents, stopText: 'Stop now and delete' },
      run: () =>
        deleteWith().catch((e: unknown) => {
          const f = classify(e);
          if (f.kind !== 'refused' || !f.held?.length) throw new Error(sentence(f));
          held = f.held;
        }),
    });
    if (yes && (!held.length || (await askWorktrees(name, held, deleteWith)))) toast(`${name} deleted.`);
  };
  return { name, rename, settings: () => openSettings({ section: 'workspace', workspace: ws }), del };
}

/** On a workspace's own page: shows its Settings tab, which Settings… opens there instead of the Settings window. */
export const ShowWorkspaceTab = createContext<{ ws: string; show: (tab: 'settings') => void } | null>(null);

/** `onNew`: where the menu can add an agent to the workspace (the sidebar), it is the first item. */
function Items({ ws, onNew }: { ws: string; onNew?: () => void }) {
  const a = useWorkspaceActions(ws);
  const onPage = useContext(ShowWorkspaceTab);
  const settings = onPage?.ws === ws ? () => onPage.show('settings') : a.settings;
  const page = useOpenable(workspaceOf(ws), { menu: false });
  const changeIcon = (e: MouseEvent) => {
    page.onClick(e);
    askIcon(ws);
  };
  return (
    <>
      {onNew && (
        <>
          <MenuItem icon={<Plus size={14} />} onClick={onNew}>
            New agent…
          </MenuItem>
        </>
      )}
      <MenuItem icon={<Pencil size={14} />} onClick={a.rename}>
        Rename workspace…
      </MenuItem>
      <MenuItem icon={<Shapes size={14} />} onClick={changeIcon}>
        Change icon…
      </MenuItem>
      <MenuItem icon={<Settings size={14} />} onClick={settings}>
        Settings…
      </MenuItem>
      <MoveTo ws={ws} />
      <MenuSeparator />
      <MenuItem icon={<Trash2 size={14} />} danger onClick={() => void a.del()}>
        Delete workspace…
      </MenuItem>
    </>
  );
}

/** Right-click on what names the workspace opens its actions. */
export function WorkspaceContextMenu({ ws, onNew, children }: { ws: string; onNew?: () => void; children: ReactNode }) {
  return (
    <ContextMenu
      items={
        <>
          <OpenItems opens={workspaceOf(ws)} />
          <MenuSeparator />
          <Items ws={ws} onNew={onNew} />
        </>
      }
    >
      {children}
    </ContextMenu>
  );
}

/** The … button that opens the same actions. */
export function WorkspaceMore({ ws, onNew }: { ws: string; onNew?: () => void }) {
  return (
    <Menu
      align="end"
      trigger={
        <IconButton label="Workspace actions">
          <Ellipsis size={14} />
        </IconButton>
      }
    >
      <Items ws={ws} onNew={onNew} />
    </Menu>
  );
}
