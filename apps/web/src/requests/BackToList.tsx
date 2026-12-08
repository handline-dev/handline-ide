// The way back to the list when a pane too narrow for both shows a chosen row in the list's place.
import { ChevronLeft } from 'lucide-react';
import { Button } from '#src/ui/Button.tsx';

/** Named for where it goes; `inline` sits in a title line, else it is a bar of its own. */
export function BackToList({ onBack, inline }: { onBack: () => void; inline?: boolean }) {
  const button = (
    <Button variant="ghost" size="sm" icon={<ChevronLeft />} onClick={onBack} className="text-muted hover:text-fg">
      Requests
    </Button>
  );
  if (inline) return button;
  return <div className="flex shrink-0 items-center border-b border-border px-1 py-1">{button}</div>;
}
