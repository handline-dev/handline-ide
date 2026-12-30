import type { progressWork } from '@handline/app-data';
import { STATE } from '#src/ui/taskLook.tsx';
import { Linked } from '#src/ui/Markdown.tsx';

export type Work = ReturnType<typeof progressWork>[number];

const TONE: Partial<Record<Work['mark'], string>> = { doing: 'text-success', stopped: 'text-danger' };

/** Under a request's title: a line for each task its state comes from, with who works on it or why it cannot go on. */
export function WorkLines({ work }: { work: Work[] }) {
  return (
    <div className="flex flex-col gap-1 pb-1">
      {work.map((w) => {
        const s = STATE[w.mark];
        return (
          <p key={w.task} className="flex min-w-0 items-center gap-1.5 text-sm text-muted">
            <s.icon size={14} className={`shrink-0 ${TONE[w.mark] ?? ''}`} aria-label={s.word} />
            <span className="shrink-0">
              <Linked text={`T${w.task}`} />
            </span>
            <span className="min-w-0 truncate text-fg">{w.title}</span>
            {/* On this one line the note runs on from the title, so "After …" is not capitalised. */}
            {w.note && <span className={`shrink-0 ${w.red ? 'text-danger' : ''}`}>· {w.note.replace(/^After /, 'after ')}</span>}
          </p>
        );
      })}
    </div>
  );
}
