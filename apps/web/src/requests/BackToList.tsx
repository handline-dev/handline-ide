// The way back to the list when a pane too narrow for both shows a chosen row in the list's place.
import { ChevronLeft } from 'lucide-react';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';

export function BackToList({ onBack }: { onBack: () => void }) {
  return (
    <div className="flex shrink-0 items-center border-b border-border px-1 py-1">
      <Button variant="ghost" size="sm" icon={<ChevronLeft />} onClick={onBack} className="text-muted hover:text-fg">
        Requests
      </Button>
    </div>
  );
}

/** The same way back as an icon, for a title line that has room for no more. */
export function BackIcon({ onBack }: { onBack: () => void }) {
  return (
    <IconButton label="Back to Requests" onClick={onBack}>
      <ChevronLeft size={16} />
    </IconButton>
  );
}
