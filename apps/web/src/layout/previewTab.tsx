// How a preview tab (tree.ts `preview`) is drawn in a tab bar: what the town is beside for now, in italics with its footprints, and a pin.
import { Footprints, Pin } from 'lucide-react';
import type { TabItem } from '#src/ui/Tabs.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';

/** The look of a preview tab titled `title`; its pin calls `keep`. */
export function previewLook(title: string, keep: () => void): Partial<TabItem> {
  const pin = (e: React.MouseEvent) => {
    e.stopPropagation();
    keep();
  };
  return {
    label: <span className="italic">{title}</span>,
    icon: <Footprints size={14} />,
    mark: (
      <IconButton size="sm" label={`Pin ${title}`} onClick={pin}>
        <Pin size={12} />
      </IconButton>
    ),
  };
}
