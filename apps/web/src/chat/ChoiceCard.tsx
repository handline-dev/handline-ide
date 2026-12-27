import { ChevronRight, type LucideIcon } from 'lucide-react';

/** One way to start, as a card: its icon, name and one line. */
export function ChoiceCard({ icon: Icon, name, line, onClick }: { icon: LucideIcon; name: string; line: string; onClick: () => void }) {
  return (
    <button type="button" onClick={onClick} className="flex items-center gap-3 rounded-md border border-border px-3 py-3 text-left">
      <Icon size={16} className="shrink-0 text-muted" aria-hidden />
      <span className="min-w-0 flex-1">
        <span className="block text-sm font-medium">{name}</span>
        <span className="block truncate text-xs text-muted">{line}</span>
      </span>
      <ChevronRight size={14} className="shrink-0 text-muted" aria-hidden />
    </button>
  );
}
