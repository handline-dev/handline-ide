// A look around a demo office, offered from the town (TourNote.tsx) and never forced: a panel on the left walks the founder through the
// office on the right, a stop at a time with the thing it is about lit (tour.ts, Spotlight.tsx). It makes no team.
import { ArrowLeft, ArrowRight, Check } from 'lucide-react';
import { useState } from 'react';
import { Inside } from '#src/town/Inside.tsx';
import { DEMO_HOUSE, STOPS } from '#src/town/tour.ts';
import { Button } from '#src/ui/Button.tsx';
import { useShortcut } from '#src/ui/shortcut.ts';

export function Tour({ onDone }: { onDone: () => void }) {
  const [at, setAt] = useState(0);
  const last = at === STOPS.length - 1;
  const stop = STOPS[at];
  const next = () => (last ? onDone() : setAt(at + 1));
  const back = () => setAt(Math.max(0, at - 1));
  // The walk keys step the tour, ahead of the founder's walk.
  useShortcut('town.left', back, { capture: true, stop: true });
  useShortcut('town.right', next, { capture: true, stop: true });
  return (
    <div className="flex min-h-0 min-w-0 flex-1">
      <div className="flex w-80 shrink-0 flex-col gap-6 border-r border-border p-6">
        <div className="flex items-center gap-3">
          <div className="h-1 flex-1 overflow-hidden rounded-full bg-hover">
            <div className="h-full bg-accent transition-all" style={{ width: `${((at + 1) / STOPS.length) * 100}%` }} />
          </div>
          {!last && (
            <Button variant="ghost" size="sm" onClick={onDone}>
              Skip tour
            </Button>
          )}
        </div>
        <div className="my-auto flex flex-col gap-6">
          <div className="flex min-h-28 flex-col gap-2">
            <h2 className="text-lg font-medium">{stop.title}</h2>
            {[stop.text].flat().map((line, i) => (
              <p key={i} className="text-sm text-muted">
                {line}
              </p>
            ))}
          </div>
          <div className="flex gap-2">
            <Button variant="ghost" icon={<ArrowLeft />} size="lg" className="flex-1" disabled={at === 0} onClick={back}>
              Back
            </Button>
            <Button variant="primary" icon={last ? <Check /> : <ArrowRight />} iconEnd={!last} size="lg" className="flex-1" onClick={next}>
              {last ? 'Done' : 'Next'}
            </Button>
          </div>
        </div>
      </div>
      <Inside house={DEMO_HOUSE} cameIn={false} onBack={onDone} demo spot={stop.spot} />
    </div>
  );
}
