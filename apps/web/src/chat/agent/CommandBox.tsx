import { Check, Copy } from 'lucide-react';
import { useCopy } from '#src/ui/copy.ts';
import { IconButton } from '#src/ui/IconButton.tsx';

/** A running thing's full command in a grey mono box with its copy button inside; its last output lines follow when it has them. */
export function CommandBox({ command, lines = [] }: { command: string; lines?: string[] }) {
  const { copied, copy } = useCopy();
  return (
    <div className="relative mt-1 ml-5.25 rounded-md bg-surface py-1.5 pr-9 pl-2 font-mono text-xs">
      <p className="wrap-break-word whitespace-pre-wrap text-fg select-text">{command}</p>
      {lines.map((l, i) => (
        <p key={i} className="mt-1 wrap-break-word whitespace-pre-wrap text-muted select-text [tab-size:2]">
          {l}
        </p>
      ))}
      <span className="absolute top-0.5 right-0.5 flex">
        <IconButton label={copied ? 'Copied' : 'Copy the command'} onClick={() => copy(command, 'the command')}>
          {copied ? <Check size={14} /> : <Copy size={14} />}
        </IconButton>
      </span>
    </div>
  );
}
