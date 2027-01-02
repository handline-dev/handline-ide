// A tool whose install failed, as an alert row in the bell: its name, one short line, a click that opens what happened, and a dismiss.
import { useStatus } from '@handline/app-data';
import { CircleAlert, X } from 'lucide-react';
import { useEffect } from 'react';
import { openInstall, toolLabel, useInstalls } from '#src/install/InstallModal.tsx';
import { dismissInstall, setDismissed, useDismissed } from '#src/requests/dismissed.ts';
import { IconButton } from '#src/ui/IconButton.tsx';

/** The failed installs the person has not dismissed; a tool that installs again, or arrives, is forgotten. */
export function useInstallAlerts() {
  const loaded = !!useStatus().data;
  const { failed } = useInstalls();
  const { installs } = useDismissed();
  const over = loaded && installs.some((tool) => !failed.some((f) => f.tool === tool));
  useEffect(() => {
    if (over) setDismissed({ installs: installs.filter((tool) => failed.some((f) => f.tool === tool)) });
  }, [over, installs, failed]);
  return failed.filter((f) => !installs.includes(f.tool));
}

export function InstallAlertRow({ tool, onOpened }: { tool: string; onOpened: () => void }) {
  const press = () => {
    onOpened();
    openInstall(tool);
  };
  return (
    <div className="flex items-center gap-1 rounded-md pr-1.5 hover:bg-hover/30">
      <button type="button" onClick={press} className="flex min-w-0 flex-1 items-start gap-2.5 px-2 py-1.5 text-left">
        <CircleAlert size={16} aria-hidden className="mt-0.5 shrink-0 text-warning-text" />
        <span className="flex min-w-0 flex-1 flex-col gap-0.5">
          <span className="truncate text-fg">{toolLabel(tool)} not installed</span>
          <span className="truncate text-xs text-muted">The install did not finish</span>
        </span>
      </button>
      <IconButton label="Dismiss" onClick={() => dismissInstall(tool)}>
        <X size={14} />
      </IconButton>
    </div>
  );
}
