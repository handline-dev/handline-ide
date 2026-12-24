// What an owner with teams first sees over the city: their teams counted and the demo office's tour offered (Tour.tsx), never forced.
import { X } from 'lucide-react';
import { useTownShown } from '#src/town/Windows.tsx';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';

export function TourNote({ teams, onLook, onClose }: { teams: number; onLook: () => void; onClose: () => void }) {
  const { leftCover, rightCover } = useTownShown();
  return (
    // Over the zoom at the bottom, centred as the zoom is on what is left beside an open window.
    <div className="pointer-events-none absolute bottom-14 z-10 flex justify-center" style={{ left: leftCover, right: rightCover }}>
      <div className="pointer-events-auto flex min-w-0 items-center gap-2 rounded-lg border border-border bg-bg py-1 pr-1 pl-3 shadow-popover">
        <span className="min-w-0 truncate text-sm">{teams === 1 ? 'Your workspace is here' : `Your ${teams} workspaces are here`}</span>
        <Button onClick={onLook}>Take the tour</Button>
        <IconButton label="Close" onClick={onClose}>
          <X size={16} />
        </IconButton>
      </div>
    </div>
  );
}
