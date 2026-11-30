// Lines a change added and removed, as one pill everywhere the app tells them: green for added, red for removed.

/** "+12 −3" in a pill; a side that is zero is left out, and nothing is drawn when both are. */
export function DiffCount({ added, deleted, className = '' }: { added?: number | null; deleted?: number | null; className?: string }) {
  const a = added ?? 0;
  const d = deleted ?? 0;
  if (!a && !d) return null;
  return (
    <span
      className={`inline-flex shrink-0 items-center gap-1 rounded-full bg-surface px-1.5 font-mono text-xs leading-5 tabular-nums ${className}`}
    >
      {a > 0 && <span className="text-success">+{a}</span>}
      {d > 0 && <span className="text-danger">−{d}</span>}
    </span>
  );
}
