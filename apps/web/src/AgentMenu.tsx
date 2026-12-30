import { baseName } from '#src/format/path.ts';
import { deleteSaid, heldWords, type HeldWorktree, type WorktreeAnswer } from '@handline/app-core/shared';
import { classify, sentence, useAgentDetail, useAgents, useNameOf, useNav, useRead, useRetireAgent, useWrite } from '@handline/app-data';
import type { AgentView } from '@handline/client';
import {
  Copy,
  GitBranch,
  MessageCircle,
  Pencil,
  Pin,
  PinOff,
  RotateCw,
  Settings,
  Shirt,
  Square,
  SquareArrowOutUpRight,
  Trash2,
} from 'lucide-react';
import { use, type ReactNode } from 'react';
import { MoveToGroup } from '#src/sidebar/MoveToGroup.tsx';
import { OpenInMenu, useOpenInApps } from '#src/AgentOpenIn.tsx';
import { choose } from '#src/ui/choose.tsx';
import { OpenItems, useOpenable } from '#src/layout/openable.tsx';
import { agentSettingsOf } from '#src/layout/kinds.tsx';
import { ContextMenu, MenuItem, MenuSeparator, SubMenu } from '#src/ui/Menu.tsx';
import { confirm, prompt } from '#src/ui/modal.tsx';
import { toast } from '#src/ui/toast.tsx';
import { editLook, lookKey, lookOf, PieceMenuItems } from '#src/town/mode.tsx';
import { copy as copyTo } from '#src/ui/copy.ts';

const copy = (text: string, what: string) => void copyTo(text, `the ${what}`, { say: true });

/** A worktree that holds work: how to delete (the safe answer first); each answer is the delete, its button turning until it is done. */
const askWorktree = (name: string, held: HeldWorktree[], run: (a: WorktreeAnswer) => Promise<unknown>) =>
  choose<WorktreeAnswer>({
    title: `${name} has unsaved work`,
    description: `${name} has ${heldWords(held)}`,
    choices: [
      { value: 'force', label: 'Discard and delete', variant: 'danger', icon: <Trash2 /> },
      { value: 'save', label: 'Save and delete', variant: 'primary', icon: <GitBranch />, autoFocus: true },
    ],
    run,
  });

/** Right-click on an agent: in the IDE's sidebar the ways to open it (as its click does, `onShow` for a plain open), its name, settings,
 *  the apps to open it in, pin and delete; in Town, where it is seen, its chat, its look, the ways to open it and its settings. */
export function AgentMenu({
  agent,
  opens,
  onShow,
  inTown = false,
  children,
}: {
  agent: AgentView;
  opens: string;
  onShow: () => void;
  inTown?: boolean;
  children: ReactNode;
}) {
  const name = agent.key;
  // What the dialogs and toasts call it.
  const nameOf = useNameOf();
  const word = nameOf(name);
  // A lead with others in its workspace hands it to the daemon's next_lead.
  const led = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.lead === name && w.next_lead);
  const workspace = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.key === agent.workspace);
  const { nav, togglePin } = useNav();
  const pinned = nav.pins.includes(name);
  const detail = useAgentDetail(name).data;
  const retire = useRetireAgent(name);
  const restart = useWrite('session.restart', name);
  const stop = useWrite('session.stop', name);
  const renameTo = useWrite('agent.rename', name, { inline: true }); // the Rename window says a refusal itself
  const siblings = (useAgents().data?.agents ?? []).filter((a) => a.workspace === agent.workspace && a.key !== name).map((a) => a.name);
  // A seat is named as its agent: it has no name of its own to change.
  const seat = !!agent.hired_from;
  const rename = () =>
    void prompt({
      title: 'Rename agent',
      initial: word,
      submitText: 'Rename',
      icon: <Pencil size={14} />,
      check: (typed) => (siblings.includes(typed.trim()) ? `${typed.trim()} is in use` : undefined),
      // The modal stays, its button working, until the daemon answers; a refusal says why in it.
      run: async (value) => {
        const to = value.trim();
        if (to && to !== word) await renameTo.mutateAsync({ agent: name, to });
      },
    });
  const setLook = useWrite('setting.set', name);
  const changeLook = () =>
    void editLook({
      title: `${word} · Look`,
      look: lookOf(agent),
      save: (look) => setLook.mutateAsync({ key: 'look', value: lookKey(look), agent: name }),
    });
  const settings = useOpenable(agentSettingsOf(name));
  // Asked here, while the row is on screen, so the menu opens with its apps already in it.
  const apps = useOpenInApps();

  // The buttons turn until the daemon answers; a refusal over a worktree that holds work asks next what to do with that work.
  const remove = async () => {
    let held: HeldWorktree[] = [];
    const yes = await confirm({
      title: `Delete the ${word} agent?`,
      message: led ? `Leaves the workspace · ${nameOf(led.next_lead!)} leads ${led.name}` : 'Leaves the workspace',
      confirmText: 'Delete',
      icon: <Trash2 size={14} />,
      danger: true,
      held: { agents: [name], stopText: 'Stop now and delete' },
      run: () =>
        retire().catch((e: unknown) => {
          const f = classify(e);
          if (f.kind !== 'refused' || !f.held?.length) throw new Error(sentence(f));
          held = f.held;
        }),
    });
    if (!yes) return;
    const answer = held.length ? await askWorktree(word, held, retire) : undefined;
    if (!held.length || answer) toast(answer ? deleteSaid(answer, word) : `${word} deleted.`);
  };

  // In Town, the piece under it is picked: its own items come first.
  const piece = use(PieceMenuItems);
  const openIn = <OpenInMenu agent={name} apps={apps} />;
  const copyMenu = (
    <SubMenu label="Copy" icon={<Copy size={14} />}>
      <MenuItem icon={<Copy size={14} />} disabled={!detail?.cwd} onClick={() => detail && copy(detail.cwd, 'folder path')}>
        Folder path
      </MenuItem>
      {detail?.worktree && (
        <MenuItem icon={<Copy size={14} />} onClick={() => copy(baseName(detail.worktree!.path), 'worktree name')}>
          Worktree name
        </MenuItem>
      )}
    </SubMenu>
  );
  const settingsItem = (
    <MenuItem icon={<Settings size={14} />} onClick={settings.onClick}>
      Settings…
    </MenuItem>
  );
  const town = (
    <>
      {piece}
      <MenuItem icon={<MessageCircle size={14} />} onClick={onShow}>
        Chat
      </MenuItem>
      {!seat && (
        <MenuItem icon={<Shirt size={14} />} onClick={changeLook}>
          Change look…
        </MenuItem>
      )}
      <SubMenu label="Open" icon={<SquareArrowOutUpRight size={14} />}>
        <OpenItems opens={opens} here={onShow} />
        {openIn}
      </SubMenu>
      {copyMenu}
      <MenuSeparator />
      {settingsItem}
    </>
  );
  const ide = (
    <>
      <OpenItems opens={opens} here={onShow} />
      {openIn}
      {copyMenu}
      <MenuSeparator />
      {!seat && (
        <MenuItem icon={<Pencil size={14} />} disabled={renameTo.isPending} onClick={rename}>
          Rename…
        </MenuItem>
      )}
      {settingsItem}
      <MoveToGroup agent={agent} workspace={workspace} />
      <MenuItem icon={pinned ? <PinOff size={14} /> : <Pin size={14} />} onClick={() => togglePin(name)}>
        {pinned ? 'Unpin' : 'Pin to top'}
      </MenuItem>
      <MenuSeparator />
      {detail?.session_open && (
        <>
          <MenuItem icon={<RotateCw size={14} />} onClick={() => restart.mutate({ agent: name })}>
            Restart
          </MenuItem>
          <MenuItem icon={<Square size={14} />} onClick={() => stop.mutate({ agent: name, mode: 'close' })}>
            Stop
          </MenuItem>
          <MenuSeparator />
        </>
      )}
      <MenuItem icon={<Trash2 size={14} />} danger onClick={() => void remove()}>
        Delete…
      </MenuItem>
    </>
  );
  return <ContextMenu items={inTown ? town : ide}>{children}</ContextMenu>;
}
