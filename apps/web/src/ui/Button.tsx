import { Spinner } from '#src/ui/Loading.tsx';
import { useState, type ComponentProps, type ReactNode } from 'react';

const variants = {
  primary: 'bg-accent text-accent-fg hover:opacity-90',
  secondary: 'border border-border bg-bg text-fg hover:bg-hover',
  danger: 'bg-danger text-accent-fg hover:opacity-90',
  soft: 'bg-surface text-fg hover:bg-hover',
  ghost: 'text-muted hover:bg-hover hover:text-fg',
};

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
  /** The icon after the words, as a Continue's arrow. */
  iconEnd?: boolean;
  children?: ReactNode;
} & Look;

/** Text button: sm 24px, md 28px, lg 40px. While `busy`, a spinner over its words at their width, and disabled. */
export function Button({
  variant = 'secondary',
  size = 'md',
  className = '',
  busy = false,
  icon,
  iconEnd = false,
  children: words,
  disabled,
  ...props
}: ButtonProps) {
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
      disabled={disabled || busy}
      aria-busy={busy || undefined}
      className={`relative inline-flex shrink-0 items-center justify-center rounded-md font-medium outline-none focus-visible:ring-2 focus-visible:ring-accent disabled:pointer-events-none ${busy ? '' : 'disabled:opacity-40'} ${sizes[size]} ${variants[variant]} ${className}`}
    >
      {busy ? (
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

/** A call a button makes: `busy` while it runs, the refusal in words if it failed; `go` resolves true on success. */
export function useAction() {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const go = async (call: () => Promise<unknown>): Promise<boolean> => {
    setBusy(true);
    setError(null);
    try {
      await call();
      return true;
    } catch (e) {
      setError(e);
      return false;
    } finally {
      setBusy(false);
    }
  };
  return { busy, error, go, reset: () => setError(null) };
}
