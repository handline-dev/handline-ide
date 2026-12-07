// A file's text before and after, as a proposal's step shows it: the changed lines with a little around them.
import { textDiff, type TextLine } from '@handline/app-core/shared';
import { DiffLines } from '#src/tools/TaskDiff.tsx';

/** Changed lines with two unchanged lines around each; a longer unchanged run reads as one line saying how many it hides. */
function folded(lines: TextLine[]): (TextLine | { hidden: number })[] {
  const changed = (i: number) => lines.slice(Math.max(0, i - 2), i + 3).some((l) => l.kind !== 'same');
  // A lone unchanged line between two kept ones is drawn: its fold line would take the same room.
  const near = lines.map((_, i) => changed(i) || (i > 0 && i < lines.length - 1 && changed(i - 1) && changed(i + 1)));
  const out: (TextLine | { hidden: number })[] = [];
  lines.forEach((l, i) => {
    if (near[i]) return out.push(l);
    const last = out.at(-1);
    if (last && 'hidden' in last) last.hidden++;
    else out.push({ hidden: 1 });
  });
  return out;
}

export function TextDiff({ before, after }: { before: string; after: string }) {
  return (
    <div className="flex flex-col overflow-hidden rounded-md border border-border font-mono text-xs leading-6">
      {folded(textDiff(before, after)).map((l, k) =>
        'hidden' in l ? (
          <span key={k} className="bg-muted/10 px-3 font-sans text-muted">
            {l.hidden} unchanged {l.hidden === 1 ? 'line' : 'lines'}
          </span>
        ) : (
          <DiffLines key={k} lines={[l]} />
        ),
      )}
    </div>
  );
}
