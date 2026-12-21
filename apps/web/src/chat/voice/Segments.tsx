/** One choice of a few, side by side in one outline: the reading speed, the language Apple hears in. */
export function Segments<T>({ items, value, pick }: { items: { value: T; label: string }[]; value: T; pick: (v: T) => void }) {
  return (
    <div className="flex divide-x divide-border overflow-hidden rounded-md border border-border">
      {items.map((i) => (
        <button
          key={i.label}
          type="button"
          aria-pressed={value === i.value}
          title={i.label}
          onClick={() => pick(i.value)}
          className={`h-7 min-w-0 flex-1 truncate px-1 text-xs tabular-nums outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-inset ${value === i.value ? 'bg-selected font-medium text-accent' : 'text-fg hover:bg-hover'}`}
        >
          {i.label}
        </button>
      ))}
    </div>
  );
}
