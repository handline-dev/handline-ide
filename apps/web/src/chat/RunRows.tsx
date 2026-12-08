// The last rows a finished command printed, under its card: a founder's own `!` command and a run an agent asked for draw them alike.

/** `command` drops the window's first row when it only repeats the command the card already shows. */
export function RunRows({ rows, command, className = '' }: { rows?: string; command: string; className?: string }) {
  const shown = rows?.startsWith(`$ ${command}\n`) ? rows.slice(command.length + 3) : rows;
  if (!shown) return null;
  return (
    <pre className={`max-h-80 overflow-auto px-3 py-2 font-mono text-xs break-all whitespace-pre-wrap text-muted ${className}`}>
      {shown}
    </pre>
  );
}
