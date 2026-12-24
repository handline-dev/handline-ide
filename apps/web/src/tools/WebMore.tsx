// The Web tab's bar menu: the page's developer tools, the Downloads folder on the Mac app, and the size the page is laid out at.
import type { WebSize } from '@handline/app-core/shared';
import { Camera, Ellipsis, ExternalLink, FolderOpen, SquareCode, SquareDashedMousePointer } from 'lucide-react';
import { shell } from '#src/shell.ts';
import { useAction } from '#src/ui/Button.tsx';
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

export type NarrowTools = { onShot?: () => void; onPick?: () => void; external?: string };

/** `narrow`: the bar's own buttons for these are folded here when the bar is narrow. */
export function WebMore({
  size,
  onSize,
  onDevTools,
  narrow,
}: {
  size: Size;
  onSize: (s: Size) => void;
  onDevTools: () => void;
  narrow?: NarrowTools;
}) {
  const downloads = shell()?.webDownloadsOpen;
  const call = useAction();
  return (
    <Menu align="end" trigger={<IconButton label="More">{<Ellipsis size={14} />}</IconButton>}>
      {narrow?.onShot && (
        <MenuItem icon={<Camera size={14} />} onClick={narrow.onShot}>
          Screenshot
        </MenuItem>
      )}
      {narrow?.onPick && (
        <MenuItem icon={<SquareDashedMousePointer size={14} />} onClick={narrow.onPick}>
          Pick an element
        </MenuItem>
      )}
      {narrow?.external && (
        <MenuItem icon={<ExternalLink size={14} />} onClick={() => window.open(narrow.external, '_blank', 'noopener')}>
          Open in external browser
        </MenuItem>
      )}
      <MenuItem icon={<SquareCode size={14} />} onClick={onDevTools}>
        Developer tools
      </MenuItem>
      {downloads && (
        <MenuItem icon={<FolderOpen size={14} />} onClick={() => void call.go(downloads)}>
          Downloads
        </MenuItem>
      )}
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
