import { ChevronDown } from 'lucide-react';
import type { ComponentProps, ReactNode } from 'react';
import { InfoTip } from '#src/ui/InfoTip.tsx';

export const control =
  'h-8 w-full rounded-md border border-border bg-bg px-2 text-sm text-fg outline-none placeholder:text-muted focus:border-accent disabled:opacity-40';

/** A labeled form row: the label above (with an (i) for `info`), the control, then a muted hint or a danger error under it. */
export function Field({
  label,
  info,
  hint,
  error,
  children,
}: {
  label: string;
  info?: ReactNode;
  hint?: ReactNode;
  error?: ReactNode;
  children: ReactNode;
}) {
  return (
    <label className="flex flex-col gap-1">
      <span className="flex items-center gap-1 text-xs font-medium text-muted">
        {label}
        {info && <InfoTip label={`About ${label}`}>{info}</InfoTip>}
      </span>
      {children}
      {error ? (
        <span className="text-xs text-danger" role="alert">
          {error}
        </span>
      ) : (
        hint && <span className="text-xs text-muted">{hint}</span>
      )}
    </label>
  );
}

export function Input({ className = '', ...props }: ComponentProps<'input'>) {
  return <input {...props} className={`${control} ${className}`} />;
}

/** A drop-down with its own arrow, kept off the box's edge; `wrap` sizes the whole control (full width by default). */
export function Select({ className = '', wrap = 'w-full', ...props }: ComponentProps<'select'> & { wrap?: string }) {
  return (
    <span className={`relative block ${wrap}`}>
      <ChevronDown size={14} className="pointer-events-none absolute top-1/2 right-2 -translate-y-1/2 text-muted" aria-hidden />
      <select {...props} className={`${control} appearance-none pr-7 ${className}`} />
    </span>
  );
}
