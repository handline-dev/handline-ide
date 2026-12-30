// What a task's page takes from the task for the files and pictures its texts name.
import { useRead } from '@handline/app-data';
import type { ReactNode } from 'react';
import { filesAgent } from '#src/tools/subtasks.ts';
import { FilesOf, useOpenTab } from '#src/layout/openTab.tsx';
import { useWebTabBeside } from '#src/chat/WebBeside.tsx';
import { PictureSizes } from '#src/ui/Markdown.tsx';

/** The files a task names are its agent's, a temp's too; the pictures its texts name take their room by the task's sizes. */
export function TaskFiles({ id, children }: { id: number; children: ReactNode }) {
  const t = useRead('task.get', { task: id }).data;
  const agents = useRead('agents.list', {}).data?.agents;
  const agent = t && agents ? filesAgent(t, agents) : null;
  // The page its agent kept for the person goes beside the task, as beside the chat.
  // eslint-disable-next-line no-restricted-syntax -- no click: the kept page is laid by itself
  const openTab = useOpenTab();
  useWebTabBeside(agent ?? '', openTab);
  return (
    <FilesOf.Provider value={agent}>
      <PictureSizes value={t?.attachments}>{children}</PictureSizes>
    </FilesOf.Provider>
  );
}
