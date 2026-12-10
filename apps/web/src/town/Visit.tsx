// Looking at another office from one's own: its bar says Visiting and leads back; the office itself only shows (Inside.tsx).
import { DoorOpen, Eye } from 'lucide-react';
import { InBar } from '#src/town/TownBar.tsx';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { useNarrow } from '#src/ui/narrow.ts';

/** The other offices one can visit from an office, and, in one being visited, the way back to one's own. */
export type Visits = {
  offices: readonly { key: string; name: string; place?: string }[];
  go: (key: string) => void;
  back?: () => void;
};

/** The bar of an office being visited; a phone's has room for the way back alone. */
export function VisitBar({ onBack }: { onBack: () => void }) {
  const narrow = useNarrow();
  return (
    <>
      {!narrow && (
        <InBar side="left">
          <span className="flex h-6 items-center gap-1 rounded-md bg-surface px-2 text-xs font-medium whitespace-nowrap text-muted">
            <Eye size={12} />
            Visiting
          </span>
        </InBar>
      )}
      <InBar side="right">
        {narrow ? (
          <IconButton label="Back to my office" onClick={onBack}>
            <DoorOpen size={16} />
          </IconButton>
        ) : (
          <Button size="sm" icon={<DoorOpen />} onClick={onBack}>
            Back to my office
          </Button>
        )}
      </InBar>
    </>
  );
}
