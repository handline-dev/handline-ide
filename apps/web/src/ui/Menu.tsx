import { ContextMenu as CM } from '@base-ui/react/context-menu';
import { Menu as M } from '@base-ui/react/menu';
import { Check, ChevronRight } from 'lucide-react';
import type { MouseEvent, ReactElement, ReactNode, RefObject } from 'react';
import { floatingSurface } from '#src/ui/Popover.tsx';

/** A list of actions on the popover surface; arrow keys and type-ahead come with it. */
export function Menu({
  trigger,
  side = 'bottom',
  align = 'start',
  anchor,
  onOpen,
  children,
}: {
  trigger: ReactElement;
  side?: 'top' | 'bottom';
  align?: 'start' | 'center' | 'end';
  /** What the menu lines up with, when not its trigger: a split button's whole width. */
  anchor?: RefObject<Element | null>;
  /** Called each time it opens, for a list that must be read fresh. */
  onOpen?: () => void;
  children: ReactNode;
}) {
  return (
    <M.Root onOpenChange={(open) => open && onOpen?.()}>
      <M.Trigger render={trigger} />
      <M.Portal>
        <M.Positioner side={side} align={align} anchor={anchor} sideOffset={4} collisionPadding={8} className="z-60">
          <M.Popup className={`${floatingSurface} min-w-40 p-1`}>{children}</M.Popup>
        </M.Positioner>
      </M.Portal>
    </M.Root>
  );
}

/** The same menu, opened by its owner rather than by a trigger of its own, lined up with `anchor`. */
export function MenuAt({
  anchor,
  open,
  onOpenChange,
  align = 'center',
  children,
}: {
  anchor: RefObject<Element | null>;
  align?: 'start' | 'center' | 'end';
  open: boolean;
  onOpenChange: (open: boolean) => void;
  children: ReactNode;
}) {
  return (
    <M.Root open={open} onOpenChange={onOpenChange}>
      <M.Portal>
        <M.Positioner side="bottom" align={align} anchor={anchor} sideOffset={4} collisionPadding={8} className="z-60">
          <M.Popup className={`${floatingSurface} min-w-40 p-1`}>{children}</M.Popup>
        </M.Positioner>
      </M.Portal>
    </M.Root>
  );
}

/** The same menu, opened by right-click (or long press) anywhere in `children`, at the pointer; while `disabled`, the page's own. */
export function ContextMenu({ items, disabled, children }: { items: ReactNode; disabled?: boolean; children: ReactNode }) {
  return (
    <CM.Root disabled={disabled}>
      <CM.Trigger className="contents">{children}</CM.Trigger>
      <CM.Portal>
        <CM.Positioner collisionPadding={8} className="z-60">
          <CM.Popup className={`${floatingSurface} min-w-40 p-1`}>{items}</CM.Popup>
        </CM.Positioner>
      </CM.Portal>
    </CM.Root>
  );
}

export function MenuItem({
  onClick,
  icon,
  danger,
  disabled,
  checked,
  end,
  note,
  dimsItself,
  children,
}: {
  onClick?: (e: MouseEvent) => void;
  icon?: ReactNode;
  danger?: boolean;
  disabled?: boolean;
  /** Marks the current choice with a check at the end. */
  checked?: boolean;
  /** In gray at its right end: what the choice means, or its shortcut. */
  end?: string;
  /** A small gray line under the choice. */
  note?: string | null;
  /** While disabled its content says which parts are dim, so a reason in it stays readable. */
  dimsItself?: boolean;
  children: ReactNode;
}) {
  return (
    <M.Item
      onClick={onClick}
      disabled={disabled}
      className={`flex ${note ? 'min-h-7 py-1' : 'h-7'} cursor-default items-center gap-2 rounded-sm px-2 text-sm outline-none select-none data-[highlighted]:bg-hover ${dimsItself ? '' : 'data-[disabled]:opacity-40'} ${
        danger ? 'text-danger' : 'text-fg'
      }`}
    >
      {icon && <span className="grid size-4 place-items-center text-muted">{icon}</span>}
      <span className="flex-1">
        {children}
        {note && <span className="block text-xs text-muted">{note}</span>}
      </span>
      {end && <span className="pl-6 text-xs text-muted tabular-nums">{end}</span>}
      {checked && <Check size={14} className="text-muted" />}
    </M.Item>
  );
}

/** A nested menu inside a Menu or ContextMenu: `label` opens `children` beside it. */
export function SubMenu({
  label,
  icon,
  checked,
  children,
}: {
  label: ReactNode;
  icon?: ReactNode;
  /** The current choice is inside it. */
  checked?: boolean;
  children: ReactNode;
}) {
  return (
    <M.SubmenuRoot>
      <M.SubmenuTrigger className="flex h-7 cursor-default items-center gap-2 rounded-sm px-2 text-sm text-fg outline-none select-none data-[highlighted]:bg-hover data-[popup-open]:bg-hover">
        {icon && <span className="grid size-4 place-items-center text-muted">{icon}</span>}
        <span className="flex-1">{label}</span>
        {checked && <Check size={14} className="text-muted" />}
        <ChevronRight size={14} className="text-muted" />
      </M.SubmenuTrigger>
      <M.Portal>
        <M.Positioner side="right" align="start" sideOffset={2} collisionPadding={8} className="z-60">
          <M.Popup className={`${floatingSurface} min-w-40 p-1`}>{children}</M.Popup>
        </M.Positioner>
      </M.Portal>
    </M.SubmenuRoot>
  );
}

export function MenuSeparator() {
  return <M.Separator className="my-1 h-px bg-border" />;
}

/** A menu's heading: what its items choose. */
export function MenuLabel({ children }: { children: ReactNode }) {
  return <div className="truncate px-2 py-1 text-xs text-muted select-none">{children}</div>;
}
