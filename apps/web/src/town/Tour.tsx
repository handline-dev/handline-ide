// The town's first run, in place of the town until it ends: a panel on the left walks the founder through a demo office on the right, a
// stop at a time with the thing it is about lit (tour.ts, Spotlight.tsx); the last stop makes the founder's own team, its office shown
// as each kind is picked. Skipped or finished, it never comes back.
import { ArrowRight } from 'lucide-react';
import { useState } from 'react';
import { Inside } from '#src/town/Inside.tsx';
import { DEMO_HOUSE, previewOf, STOPS } from '#src/town/tour.ts';
import { Button } from '#src/ui/Button.tsx';
import { OperationProgress } from '#src/ui/OperationProgress.tsx';
import { ICONS, useMakeTeam } from '#src/NewWorkspace.tsx';
import { checkName, freeName, STARTERS } from '#src/newTeam.ts';
import { Field, Input } from '#src/ui/Field.tsx';
import { useTakenNames } from '#src/workspace/NameStep.tsx';

const noop = () => undefined;
const PREVIEW_HOUSE = previewOf();

/** `onDone` ends the tour; `onMade` too, with the name of the team it made. */
export function Tour({ onDone, onMade }: { onDone: () => void; onMade: (name: string) => void }) {
  const [at, setAt] = useState(0);
  const last = at === STOPS.length;
  const [kind, setKind] = useState(STARTERS[1]);
  const team = useMakeTeam();
  const taken = useTakenNames();
  const [typed, setTyped] = useState<string | null>(null);
  const check = checkName(typed ?? freeName(kind.name, taken), taken);
  const pickKind = (s: (typeof STARTERS)[number]) => {
    setKind(s);
    setTyped(null);
  };
  const stop = STOPS[at];
  return (
    <div className="flex min-h-0 min-w-0 flex-1">
      <div className="flex w-80 shrink-0 flex-col gap-6 border-r border-border p-6">
        <div className="h-1 overflow-hidden rounded-full bg-hover">
          <div className="h-full bg-accent transition-all" style={{ width: `${((at + 1) / (STOPS.length + 1)) * 100}%` }} />
        </div>
        <div className="mt-auto flex flex-col gap-2">
          <h2 className="text-lg font-medium">{last ? 'Make your workspace' : stop.title}</h2>
          <p className="text-sm text-muted">{last ? 'It starts with a lead.' : stop.text}</p>
        </div>
        {last && !team.made && (
          <div className="grid grid-cols-2 gap-2">
            {STARTERS.map((s) => (
              <button
                key={s.word}
                type="button"
                onClick={() => pickKind(s)}
                className={`flex h-16 flex-col items-center justify-center gap-1 rounded-lg border text-sm ${s === kind ? 'border-accent bg-accent/10' : 'border-border hover:bg-hover/30'}`}
              >
                <span className="text-muted [&>svg]:size-5">{ICONS[s.word]}</span>
                {s.word}
              </button>
            ))}
          </div>
        )}
        {last && !team.made && (
          <Field label="Name" error={typed ? check.error : undefined}>
            <Input value={typed ?? check.name} onChange={(e) => setTyped(e.target.value)} />
          </Field>
        )}
        {team.made ? (
          <OperationProgress
            operation={team.made.operation}
            failed="The workspace was not made."
            onDone={() => onMade(team.made!.name)}
            close={onDone}
          />
        ) : (
          <div className="mb-auto flex flex-col gap-2">
            {last ? (
              <Button
                variant="primary"
                icon={<ArrowRight />}
                iconEnd
                size="lg"
                disabled={!team.ready || !!check.error}
                onClick={() => team.make(check.name, { role: kind.role })}
              >
                Continue
              </Button>
            ) : (
              <Button variant="primary" icon={<ArrowRight />} iconEnd size="lg" onClick={() => setAt(at + 1)}>
                {at === 0 ? 'Start the tour' : 'Next'}
              </Button>
            )}
            <Button variant="ghost" onClick={onDone}>
              {last ? 'Not now' : 'Skip'}
            </Button>
          </div>
        )}
      </div>
      {last ? (
        <Inside house={PREVIEW_HOUSE} cameIn={false} onBack={noop} demo />
      ) : (
        <Inside house={DEMO_HOUSE} cameIn={false} onBack={noop} demo spot={stop.spot} />
      )}
    </div>
  );
}
