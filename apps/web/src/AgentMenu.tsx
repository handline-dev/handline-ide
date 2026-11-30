import { baseName } from '#src/format/path.ts';
import { deleteSaid, heldWords, type HeldWorktree, type WorktreeAnswer } from '@handline/app-core';
import { classify, sentence, useAgentDetail, useNameOf, useNav, useRead, useRetireAgent, useWrite } from '@handline/app-data';
import type { AgentView } from '@handline/client';
import { Copy, FolderOpen, GitBranch, Pencil, Pin, PinOff, Settings, Trash2 } from 'lucide-react';
import type { ReactNode } from 'react';
import { OpenInItems, useOpenInApps } from '#src/AgentOpenIn.tsx';
import { Button } from '#src/ui/Button.tsx';
import { OpenItems, useOpenable } from '#src/layout/openable.tsx';
import { agentSettingsOf } from '#src/layout/kinds.tsx';
import { ContextMenu, MenuItem, MenuSeparator, SubMenu } from '#src/ui/Menu.tsx';
import { confirm, ModalFrame, openModal, prompt } from '#src/ui/modal.tsx';
import { toast } from '#src/ui/toast.tsx';
import { copy as copyTo } from '#src/ui/copy.ts';

const copy = (text: string, what: string) => void copyTo(text, `the ${what}`, { say: true });

/** A worktree that holds work: how to delete (the safe answer first), or undefined to keep the agent. */
function askWorktree(name: string, held: HeldWorktree[]) {
  return openModal<WorktreeAnswer>((close) => (
    <ModalFrame
      title={`${name} has work in its worktree`}
      description={`${name} has ${heldWords(held)}. Nothing is deleted until you pick.`}
      onClose={() => close()}
      footer={
        <>
          <Button onClick={() => close()}>Cancel</Button>
          <Button variant="danger" onClick={() => close('force')}>
            Delete and lose the files
          </Button>
          <Button onClick={() => close('keep')}>Delete, keep the worktree</Button>
          <Button variant="primary" icon={<GitBranch />} autoFocus onClick={() => close('save')}>
            Save to a branch, then delete
          </Button>
        </>
      }
    />
  ));
}

/** Right-click on an agent row: open it (as its click does, `onShow` for a plain open), pin, its settings tab, open in, delete. */
export function AgentMenu({
  agent,
  opens,
  onShow,
  children,
}: {
  agent: AgentView;
  opens: string;
  onShow: () => void;
  children: ReactNode;
}) {
  const name = agent.key;
  // What the dialogs and toasts call it.
  const nameOf = useNameOf();
  const word = nameOf(name);
  // A lead with others in its workspace hands it to the daemon's next_lead.
  const led = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.lead === name && w.next_lead);
  const { nav, togglePin } = useNav();
  const pinned = nav.pins.includes(name);
  const detail = useAgentDetail(name).data;
  const retire = useRetireAgent(name);
  const renameTo = useWrite('agent.rename', name);
  // A seat is named as its agent: it has no name of its own to change.
  const seat = !!agent.hired_from;
  const rename = () =>
    void prompt({
      title: `Rename ${word}`,
      initial: word,
      submitText: 'Rename',
      icon: <Pencil size={14} />,
      // The modal stays, its button working, until the daemon answers; a refusal says why in it.
      run: async (value) => {
        const to = value.trim();
        if (to && to !== word) await renameTo.mutateAsync({ agent: name, to });
      },
    });
  const settings = useOpenable(agentSettingsOf(name));
  // Asked here, while the row is on screen, so the menu opens with its apps already in it.
  const apps = useOpenInApps();

  const remove = async () => {
    if (
      !(await confirm({
        title: `Delete ${word}?`,
        message: led
          ? `Its terminal closes and it leaves the team. ${nameOf(led.next_lead!)} leads ${led.name} from then on.`
          : 'Its terminal closes and it leaves the team.',
        confirmText: 'Delete',
        icon: <Trash2 size={14} />,
        danger: true,
      }))
    )
      return;
    const attempt = (worktree?: WorktreeAnswer) =>
      retire(
        {
          onSuccess: () => toast(worktree ? deleteSaid(worktree, word) : `${word} deleted.`),
          onError: (e) => {
            const f = classify(e);
            if (f.kind === 'refused' && f.held?.length) void askWorktree(word, f.held).then((a) => a && attempt(a));
            else toast(sentence(f), { tone: 'warning' });
          },
        },
        worktree,
      );
    attempt();
  };

  return (
    <ContextMenu
      items={
        <>
          <OpenItems opens={opens} here={onShow} />
          <MenuSeparator />
          <MenuItem icon={pinned ? <PinOff size={14} /> : <Pin size={14} />} onClick={() => togglePin(name)}>
            {pinned ? 'Unpin' : 'Pin to top'}
          </MenuItem>
          {!seat && (
            <MenuItem icon={<Pencil size={14} />} disabled={renameTo.isPending} onClick={rename}>
              Rename…
            </MenuItem>
          )}
          <MenuItem icon={<Settings size={14} />} onClick={settings.onClick}>
            Settings…
          </MenuItem>
          <MenuSeparator />
          {/* Opening a folder or an app needs the desktop app on a Mac; in a browser the paths can be copied. */}
          <SubMenu label="Open in" icon={<FolderOpen size={14} />}>
            {apps.length > 0 && <OpenInItems agent={name} apps={apps} />}
            <MenuItem icon={<Copy size={14} />} disabled={!detail?.cwd} onClick={() => detail && copy(detail.cwd, 'folder path')}>
              Copy folder path
            </MenuItem>
            {detail?.worktree && (
              <MenuItem icon={<Copy size={14} />} onClick={() => copy(baseName(detail.worktree!.path), 'worktree name')}>
                Copy worktree name
              </MenuItem>
            )}
          </SubMenu>
          <MenuSeparator />
          <MenuItem icon={<Trash2 size={14} />} danger onClick={() => void remove()}>
            Delete {word}
          </MenuItem>
        </>
      }
    >
      {children}
    </ContextMenu>
  );
}
