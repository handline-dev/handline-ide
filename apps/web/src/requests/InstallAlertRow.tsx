// A tool whose install failed, as an alert row in the bell: its name, one short line, and a click that opens what happened.
import { CircleAlert } from 'lucide-react';
import { openInstall, toolLabel } from '#src/install/InstallModal.tsx';

export function InstallAlertRow({ tool, onOpened }: { tool: string; onOpened: () => void }) {
  const press = () => {
    onOpened();
    openInstall(tool);
  };
  return (
    <button type="button" onClick={press} className="flex w-full items-start gap-2.5 rounded-md px-2 py-1.5 text-left hover:bg-hover/30">
      <CircleAlert size={16} aria-hidden className="mt-0.5 shrink-0 text-warning-text" />
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="truncate text-fg">{toolLabel(tool)} not installed</span>
        <span className="truncate text-xs text-muted">The install did not finish</span>
      </span>
    </button>
  );
}
