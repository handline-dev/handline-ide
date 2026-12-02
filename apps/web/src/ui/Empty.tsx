import { X } from 'lucide-react';
import { Button } from '#src/ui/Button.tsx';

/** What an empty list says, with room around it; a filter that emptied it gets a button that clears it. */
export function Empty({ text, onClear }: { text: string; onClear?: () => void }) {
  return (
    <div className="flex flex-col items-center gap-2 px-2 py-6 text-center text-sm text-muted">
      <p>{text}</p>
      {onClear && (
        <Button size="sm" variant="secondary" icon={<X />} onClick={onClear}>
          Clear filter
        </Button>
      )}
    </div>
  );
}
