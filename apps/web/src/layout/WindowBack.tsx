// A window's own Back, at the leading end of its tab bar: shown while its tab replaced what it showed in place, and goes back to that.
import { ChevronLeft } from 'lucide-react';
import type { Tab } from '#src/layout/tree.ts';
import { IconButton } from '#src/ui/IconButton.tsx';

export function WindowBack({
  tab,
  label,
  onBack,
}: {
  tab: Tab | undefined;
  label: (opens: string, title: string) => string;
  onBack: () => void;
}) {
  const last = tab?.before?.at(-1);
  if (!last) return null;
  return (
    <IconButton label={`Back to ${label(last.opens, last.title)}`} className="app-no-drag ml-1" onClick={onBack}>
      <ChevronLeft size={16} />
    </IconButton>
  );
}
