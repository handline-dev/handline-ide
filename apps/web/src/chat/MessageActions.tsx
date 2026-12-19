import { Check, Copy, Quote } from 'lucide-react';
import { IconButton } from '#src/ui/IconButton.tsx';
import { useCopy } from '#src/ui/copy.ts';
import { ListenButton } from '#src/chat/voice/Listen.tsx';

/** A line's hover buttons: copy it, quote it into the draft, and with `listen` (an agent's line: its id and who wrote it) read it aloud. */
export function Actions({
  text,
  onQuote,
  listen,
}: {
  text: string;
  onQuote: (text: string) => void;
  listen?: { id: string; who: string };
}) {
  return (
    <span className="flex gap-0.5">
      <CopyButton text={text} />
      <IconButton className="size-6!" label="Reference" onClick={() => onQuote(text)}>
        <Quote size={14} />
      </IconButton>
      {listen && <ListenButton {...listen} text={text} />}
    </span>
  );
}

/** Copies `text`, `name` in a failure's words; a check stands in for the icon for a moment to show it took. */
export function CopyButton({ text, name = 'the message' }: { text: string; name?: string }) {
  const { copied: done, copy } = useCopy();
  return (
    <IconButton className="size-6!" label={done ? 'Copied' : 'Copy'} onClick={() => copy(text, name)}>
      {done ? <Check size={14} className="text-success" /> : <Copy size={14} />}
    </IconButton>
  );
}
