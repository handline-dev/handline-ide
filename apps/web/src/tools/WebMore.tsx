// The Web tab's bar menu: the page's developer tools, and the size the page is laid out at.
import type { WebSize } from '@handline/app-core/shared';
import { Ellipsis, SquareCode } from 'lucide-react';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Menu, MenuItem, MenuSeparator } from '#src/ui/Menu.tsx';

/** The sizes a person picks; null is the pane's own size. */
export const SIZES = [
  { name: 'Pane', size: null },
  { name: 'Phone', size: { width: 393, height: 852 } },
  { name: 'Tablet', size: { width: 820, height: 1180 } },
  { name: 'Laptop', size: { width: 1280, height: 800 } },
] as const;
type Size = WebSize | null;

export function WebMore({ size, onSize, onDevTools }: { size: Size; onSize: (s: Size) => void; onDevTools: () => void }) {
  return (
    <Menu align="end" trigger={<IconButton label="More">{<Ellipsis size={14} />}</IconButton>}>
      <MenuItem icon={<SquareCode size={14} />} onClick={onDevTools}>
        Developer tools
      </MenuItem>
      <MenuSeparator />
      {SIZES.map((s) => (
        <MenuItem
          key={s.name}
          checked={s.size ? size?.width === s.size.width && size.height === s.size.height : !size}
          onClick={() => onSize(s.size)}
        >
          {s.size ? `${s.name} · ${s.size.width} × ${s.size.height}` : 'Fit pane'}
        </MenuItem>
      ))}
    </Menu>
  );
}
