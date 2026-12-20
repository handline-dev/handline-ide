import type { ComponentProps } from 'react';
import { Spinner } from '#src/ui/Loading.tsx';
import { KeyCap } from '#src/ui/KeyCap.tsx';
import { useShortcutButton, type ShortcutId } from '#src/ui/shortcut.ts';

/** Square icon-only button, 28px; `size="sm"` is 16px for inline use (a tab's close). Passes other button
 * props through, so a popover or menu can use it as its trigger. Disabled, it is dimmed and takes no hover, but keeps its tooltip.
 * While `busy`, a spinner in the icon's place, and disabled. */
export function IconButton({
  label,
  size = 'md',
  className = '',
  busy = false,
  disabled,
  children,
  shortcut,
  ...props
}: ComponentProps<'button'> & { label: string; size?: 'sm' | 'md'; busy?: boolean; shortcut?: ShortcutId }) {
  const keyed = useShortcutButton(shortcut, { disabled: disabled || busy });
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      {...props}
      {...keyed}
      disabled={disabled || busy}
      aria-busy={busy || undefined}
      className={`relative grid shrink-0 place-items-center text-muted hover:bg-hover hover:text-fg ${busy ? '' : 'disabled:opacity-40'} disabled:hover:bg-transparent disabled:hover:text-muted data-[popup-open]:bg-hover data-[popup-open]:text-fg ${
        size === 'sm' ? 'size-4 rounded-sm' : 'size-7 rounded-md'
      } ${className}`}
    >
      {busy ? <Spinner size={size === 'sm' ? 12 : 14} /> : children}
      {shortcut && <KeyCap id={shortcut} className="absolute -right-1 -bottom-1 bg-bg" />}
    </button>
  );
}
