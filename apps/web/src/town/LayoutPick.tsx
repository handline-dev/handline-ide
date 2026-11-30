// Picking an office's layout: the layouts on the left, the team's own office on the right as each would draw it, then Use.
import { Check } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { DENSITIES, WORD, type Density } from '#src/town/fit.ts';
import { Button } from '#src/ui/Button.tsx';
import { ModalFrame, openModal, type Close } from '#src/ui/modal.tsx';

type Preview = (shown: Density) => ReactNode;

function Pick({ preview, was, close }: { preview: Preview; was: Density; close: Close<Density> }) {
  const [shown, setShown] = useState(was);
  return (
    <div className="flex gap-4 pb-4" style={{ height: '70vh' }}>
      <div className="flex w-40 shrink-0 flex-col gap-2">
        {DENSITIES.map((d) => (
          <button
            key={d}
            type="button"
            onClick={() => setShown(d)}
            className={`h-10 rounded-lg border text-sm ${d === shown ? 'border-accent bg-accent/10' : 'border-border hover:bg-hover/30'}`}
          >
            {WORD[d]}
          </button>
        ))}
        <Button variant="primary" icon={<Check />} className="mt-auto" onClick={() => close(shown)}>
          Use
        </Button>
      </div>
      <div className="flex min-w-0 flex-1 overflow-hidden rounded-lg border border-border">{preview(shown)}</div>
    </div>
  );
}

/** The layout picked for an office, now `was`, `preview` drawing it in each; undefined when the founder closes it. */
export const pickLayout = (was: Density, preview: Preview) =>
  openModal<Density>((close) => (
    <ModalFrame title="Office layout" size="wide" onClose={() => close()}>
      <Pick preview={preview} was={was} close={close} />
    </ModalFrame>
  ));
