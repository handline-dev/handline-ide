/** The mark of a helper: an agent's work beside its own. */
export function SubTag({ className = '' }: { className?: string }) {
  return <span className={`shrink-0 rounded-sm border border-border px-1 text-xs text-muted ${className}`}>Sub</span>;
}
