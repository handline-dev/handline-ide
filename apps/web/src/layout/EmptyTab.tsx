// An Empty tab's launcher (Workspace's panes).
import type { ReactNode } from 'react';
import { choices, pages } from '#src/layout/kinds.tsx';
import { Button } from '#src/ui/Button.tsx';

/** An Empty tab's body: pick what it shows, the pages first, then the tab bar's + list. */
export function EmptyTab({ onPick }: { onPick: (kind: string) => void }) {
  return (
    <Launcher title="Open in this tab" items={[...pages, ...choices.filter((c) => c.kind !== 'tasks')]} onPick={(k) => onPick(k.kind)} />
  );
}

type Item = { kind: string; label: string; icon: ReactNode };
function Launcher({ title, items, onPick }: { title: string; items: Item[]; onPick: (item: Item) => void }) {
  return (
    <div className="m-auto flex max-h-full flex-col items-center gap-3 overflow-y-auto py-4">
      <p className="text-sm text-muted">{title}</p>
      <div className="flex w-60 flex-col gap-2">
        {items.map((k) => (
          <Button key={k.kind} variant="soft" size="lg" className="justify-start" onClick={() => onPick(k)}>
            {k.icon}
            {k.label}
          </Button>
        ))}
      </div>
    </div>
  );
}
