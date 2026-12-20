// A look around a demo office, offered from the town (TourNote.tsx) and never forced: a panel on the left walks the founder through the
// office on the right, a stop at a time with the thing it is about lit (tour.ts, Spotlight.tsx). It makes no team.
import { ArrowRight, Check } from 'lucide-react';
import { useState } from 'react';
import { Inside } from '#src/town/Inside.tsx';
import { DEMO_HOUSE, STOPS } from '#src/town/tour.ts';
import { Button } from '#src/ui/Button.tsx';

export function Tour({ onDone }: { onDone: () => void }) {
  const [at, setAt] = useState(0);
  const last = at === STOPS.length - 1;
  const stop = STOPS[at];
  return (
    <div className="flex min-h-0 min-w-0 flex-1">
      <div className="flex w-80 shrink-0 flex-col gap-6 border-r border-border p-6">
        <div className="h-1 overflow-hidden rounded-full bg-hover">
          <div className="h-full bg-accent transition-all" style={{ width: `${((at + 1) / STOPS.length) * 100}%` }} />
        </div>
        <div className="mt-auto flex flex-col gap-2">
          <h2 className="text-lg font-medium">{stop.title}</h2>
          {[stop.text].flat().map((line, i) => (
            <p key={i} className="text-sm text-muted">
              {line}
            </p>
          ))}
        </div>
        <div className="mb-auto flex flex-col gap-2">
          <Button
            variant="primary"
            icon={last ? <Check /> : <ArrowRight />}
            iconEnd={!last}
            size="lg"
            onClick={() => (last ? onDone() : setAt(at + 1))}
          >
            {last ? 'Done' : 'Next'}
          </Button>
          {!last && (
            <Button variant="ghost" onClick={onDone}>
              Skip
            </Button>
          )}
        </div>
      </div>
      <Inside house={DEMO_HOUSE} cameIn={false} onBack={onDone} demo spot={stop.spot} />
    </div>
  );
}
