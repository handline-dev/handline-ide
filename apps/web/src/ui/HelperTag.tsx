/** The mark of a helper: an agent's seat doing work beside its own, before the helper's name. */
export function HelperTag({ className = '' }: { className?: string }) {
  return <span className={`shrink-0 rounded-sm border border-border px-1 text-xs text-muted ${className}`}>Helper</span>;
}
