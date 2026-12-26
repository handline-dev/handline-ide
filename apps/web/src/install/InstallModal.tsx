// What a tool install is, read in the bell: its title, one sentence, the install window's log (live while it runs), and Try again once it failed.
import { RotateCw } from 'lucide-react';
import { useStatus } from '@handline/app-data';
import { missingRows, useInstall } from '#src/install/install.tsx';
import { InlinePane } from '#src/tools/TerminalTab.tsx';
import { Button } from '#src/ui/Button.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';

const LABEL: Record<string, string> = { claude: 'Claude Code', codex: 'Codex', gh: 'GitHub CLI', git: 'git' };
export const toolLabel = (tool: string) => LABEL[tool] ?? tool;

/** The tools whose install runs, or ended without the tool arriving, as daemon.status tells it. */
export function useInstalls() {
  const rows = missingRows(useStatus().data).flatMap((r) => (r.install ? [{ tool: r.tool, ...r.install }] : []));
  return { running: rows.filter((r) => !r.ended), failed: rows.filter((r) => r.ended) };
}

function InstallDetail({ tool, close }: { tool: string; close: () => void }) {
  const { running, failed, terminal, start } = useInstall(tool);
  /* eslint-disable handline/copy -- the owner-approved reason line of the install modal */
  const words = running
    ? `${toolLabel(tool)} is installing. Agents can use it once it is there.`
    : failed
      ? `${toolLabel(tool)} did not install, so agents cannot use it yet. Details has what the install printed.`
      : `${toolLabel(tool)} is installed.`;
  /* eslint-enable handline/copy */
  return (
    <ModalFrame
      title={running ? `Installing ${toolLabel(tool)}` : failed ? `${toolLabel(tool)} not installed` : toolLabel(tool)}
      onClose={close}
      footer={
        failed ? (
          <Button variant="primary" icon={<RotateCw />} onClick={start}>
            Try again
          </Button>
        ) : undefined
      }
    >
      <div className="flex flex-col gap-3 text-sm">
        <p>{words}</p>
        {terminal && (
          <div className="flex flex-col gap-1">
            <span className="text-xs text-muted">Details</span>
            <div className="flex h-60 min-w-0 flex-col overflow-hidden rounded-md border border-border">
              <InlinePane handle={terminal} />
            </div>
          </div>
        )}
      </div>
    </ModalFrame>
  );
}

export const openInstall = (tool: string) => void openModal((close) => <InstallDetail tool={tool} close={() => close()} />);
