// The parts of a pane's frame around its tabs: what its handle does by default, its split button, and the divider between two panes,
// which follows the pointer and stays where it is let go.
import { ArrowDownToLine, ArrowLeftToLine, ArrowRightToLine, ArrowUpToLine, Columns2, LayoutGrid, Rows2, X } from 'lucide-react';
import { useRef, useState, type ReactNode } from 'react';
import type { Dispatch, Grip } from '#src/Workspace.tsx';
import { shownRatio, stepRatio, type Edge, type Split, type Target } from '#src/layout/tree.ts';
import { paneMin } from '#src/layout/paneMin.ts';
import { useSize } from '#src/ui/useSize.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { ContextMenu, MenuItem, MenuSeparator } from '#src/ui/Menu.tsx';
import { Splitter } from '#src/ui/Splitter.tsx';

/** The whole tab bar `pane` goes where its handle is let go: into another pane, or beside it. */
export const gripIn =
  (dispatch: Dispatch): Grip =>
  (pane) => ({
    onDrop: (drop) => {
      if (!drop || !('pane' in drop) || (drop.pane === pane.id && drop.zone === 'center')) return;
      const to: Target = drop.zone === 'center' ? { pane: drop.pane } : { pane: drop.pane, edge: drop.zone };
      dispatch({ type: 'move', from: pane.id, tab: pane.active, tabs: pane.tabs.map((t) => t.id), to });
    },
  });

const splits: { edge: Edge | 'four'; label: string; icon: ReactNode }[] = [
  { edge: 'right', label: 'Split right', icon: <ArrowRightToLine size={14} /> },
  { edge: 'left', label: 'Split left', icon: <ArrowLeftToLine size={14} /> },
  { edge: 'down', label: 'Split down', icon: <ArrowDownToLine size={14} /> },
  { edge: 'up', label: 'Split up', icon: <ArrowUpToLine size={14} /> },
  { edge: 'four', label: 'Split in four', icon: <LayoutGrid size={14} /> },
];

/** Click splits the pane right (down when it has no room across); right-click picks where, or closes the pane. Only the splits that
 *  `fits` leave room for are offered, and none hides the button: + makes a tab. */
export function SplitButton({
  fits,
  onSplit,
  onClose,
}: {
  fits: (edge: Edge | 'four') => boolean;
  onSplit: (edge: Edge | 'four') => void;
  onClose?: () => void;
}) {
  const offered = splits.filter((s) => fits(s.edge));
  const first = offered[0];
  if (!first) return null;
  return (
    <ContextMenu
      items={
        <>
          {offered.map((s) => (
            <MenuItem key={s.edge} icon={s.icon} onClick={() => onSplit(s.edge)}>
              {s.label}
            </MenuItem>
          ))}
          {onClose && (
            <>
              <MenuSeparator />
              <MenuItem icon={<X size={14} />} onClick={onClose}>
                Close pane
              </MenuItem>
            </>
          )}
        </>
      }
    >
      <IconButton label={`${first.label} (right-click for more)`} onClick={() => onSplit(first.edge)}>
        {first.edge === 'right' || first.edge === 'left' ? <Columns2 size={16} /> : <Rows2 size={16} />}
      </IconButton>
    </ContextMenu>
  );
}

export function SplitView({ node, dispatch, children }: { node: Split; dispatch: Dispatch; children: [ReactNode, ReactNode] }) {
  const box = useRef<HTMLDivElement>(null);
  const x = node.axis === 'x';
  // Less the 1px divider: the room the two sides share.
  const size = useSize(box, (el) => Math.max(0, (x ? el.offsetWidth : el.offsetHeight) - 1), 0);
  const min = paneMin.useValue();
  // Drawn and kept at no less than each side's minimum: a layout already too tight evens out as soon as it is drawn.
  const ratio = shownRatio(node, size, min);
  const resize = (r: number) => dispatch({ type: 'resize', split: node.id, ratio: shownRatio({ ...node, ratio: r }, size, min) });
  // It follows the pointer and stays where it is let go.
  const [dragging, setDragging] = useState(false);
  const glide = dragging ? undefined : 'flex-grow 200ms ease-out';
  return (
    <div ref={box} className={`flex min-h-0 min-w-0 flex-1 ${x ? 'flex-row' : 'flex-col'}`}>
      <div className="flex min-h-0 min-w-0" style={{ flex: `${ratio} 1 0`, transition: glide }}>
        {children[0]}
      </div>
      <Splitter
        axis={node.axis}
        container={box}
        percent={ratio * 100}
        onMove={(o, along) => resize(o / along)}
        onStep={(d) => resize(stepRatio(ratio, d))}
        onDragging={setDragging}
        label={x ? 'Resize columns' : 'Resize rows'}
      />
      <div className="flex min-h-0 min-w-0" style={{ flex: `${1 - ratio} 1 0`, transition: glide }}>
        {children[1]}
      </div>
    </div>
  );
}
