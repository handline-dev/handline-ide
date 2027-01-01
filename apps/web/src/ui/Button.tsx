import { saidInPlace } from '#src/ui/inPlace.ts';
import { useShortcutButton, type ShortcutId } from '#src/ui/shortcut.ts';
import { failureOf, toastFailed } from '#src/ui/toastFailed.ts';
import type { Failure } from '#src/ui/FailureCard.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { useEffect, useRef, useState, type ComponentProps, type CSSProperties, type ReactNode } from 'react';

const variants = {
  primary: 'bg-accent text-accent-fg hover:opacity-90',
  secondary: 'border border-border bg-bg text-fg hover:bg-hover',
  danger: 'bg-danger text-accent-fg hover:opacity-90',
  soft: 'bg-surface text-fg hover:bg-hover',
  ghost: 'text-muted hover:bg-hover hover:text-fg',
};

/** Disabled, a filled button loses its colour, which means it can be pressed; the others fade. */
const GREY = 'disabled:bg-hover disabled:text-muted';
const FADED = 'disabled:opacity-40';

const sizes = {
  sm: 'h-6 gap-1.5 px-2 text-xs [&>svg]:size-3 [&>.contents>svg]:size-3',
  md: 'h-7 gap-2 px-3 text-sm [&>svg]:size-3.5 [&>.contents>svg]:size-3.5',
  lg: 'h-10 gap-2 px-4 text-base [&>svg]:size-4 [&>.contents>svg]:size-4',
};

type Variant = keyof typeof variants;
/** A primary button must say its icon; `icon={null}` is a deliberate exception. */
type Look = { variant: 'primary'; icon: ReactNode } | { variant?: Exclude<Variant, 'primary'>; icon?: ReactNode };
export type ButtonProps = Omit<ComponentProps<'button'>, 'children'> & {
  size?: keyof typeof sizes;
  busy?: boolean;
  /** Busy with a share done (0..1): its words stay and it fills from left to right to that share. */
  progress?: number;
  /** The icon after the words, as a Continue's arrow. */
  iconEnd?: boolean;
  /** Its key in the shortcut table: pressing it presses the button, and its tooltip says it. */
  shortcut?: ShortcutId;
  children?: ReactNode;
} & Look;

/** Text button: sm 24px, md 28px, lg 40px. While `busy`, a spinner over its words at their width, and disabled; with `progress`, its words over the fill. */
export function Button({
  variant = 'secondary',
  size = 'md',
  className = '',
  busy: spinning = false,
  progress,
  icon,
  iconEnd = false,
  children: words,
  disabled,
  style,
  shortcut,
  ...props
}: ButtonProps) {
  const keyed = useShortcutButton(shortcut, { disabled: disabled || spinning || progress !== undefined });
  const off = variant === 'primary' || variant === 'danger' ? GREY : FADED;
  const filling = progress !== undefined;
  const busy = spinning || filling;
  const children = iconEnd ? (
    <>
      {words}
      {icon}
    </>
  ) : (
    <>
      {icon}
      {words}
    </>
  );
  return (
    <button
      type="button"
      {...props}
      {...keyed}
      disabled={disabled || busy}
      aria-busy={busy || undefined}
      data-progress={filling || undefined}
      style={filling ? ({ ...style, '--progress': `${Math.round(Math.min(1, Math.max(0, progress)) * 100)}%` } as CSSProperties) : style}
      className={`relative inline-flex shrink-0 items-center whitespace-nowrap justify-center rounded-md font-medium outline-none focus-visible:ring-2 focus-visible:ring-accent disabled:pointer-events-none ${busy ? '' : off} ${sizes[size]} ${variants[variant]} ${className}`}
    >
      {spinning && !filling ? (
        <>
          <span className="contents [&>*]:invisible [color:transparent]">{children}</span>
          <span aria-hidden className="absolute inset-0 grid place-items-center">
            <Spinner />
          </span>
        </>
      ) : (
        children
      )}
    </button>
  );
}

/** A call a button makes: `busy` while it runs, the refusal in words if it failed; `go` resolves true on success. A second `go` while
 *  one runs (Enter pressed twice) calls nothing and resolves false. `inline`: a dialog or pane that draws `error` itself (a FailureCard
 *  above its buttons) gets the refusal there and no toast; `clear` drops it when what was typed changes. */
export function useAction({ inline = false }: { inline?: boolean } = {}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<Failure | null>(null);
  const running = useRef(false);
  const shown = useRef(true);
  useEffect(() => {
    shown.current = true;
    return () => void (shown.current = false);
  }, []);
  const go = async (call: () => Promise<unknown>): Promise<boolean> => {
    if (running.current) return false;
    running.current = true;
    setBusy(true);
    setError(null);
    try {
      await call();
      return true;
    } catch (e) {
      // A window closed while its call ran has no card left to say it in: the toast stays.
      if (inline && shown.current) {
        saidInPlace(e);
        setError(failureOf(e));
      } else toastFailed('Not done', e);
      return false;
    } finally {
      running.current = false;
      setBusy(false);
    }
  };
  return { busy, go, error, clear: () => setError(null) };
}
