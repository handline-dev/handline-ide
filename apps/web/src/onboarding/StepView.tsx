// One onboarding step's page (wide and narrow) and the moves between steps it offers.
import { Dialog } from '@base-ui/react/dialog';
import { ArrowRight, X } from 'lucide-react';
import { createContext, useContext, useEffect, useRef, type ReactNode } from 'react';
import { useNarrow } from '#src/ui/narrow.ts';
import { closeOnboarding } from '#src/onboarding/data/progress.ts';
import { Button } from '#src/ui/Button.tsx';

/** The primary button of a step: its words, its icon (an arrow by default), and what it does. `next`: once it turns true the button takes
 *  the focus, when the control that finished the step is gone with it (else the focus falls to Later). */
export type Primary = { label: ReactNode; onClick: () => void; disabled?: boolean; busy?: boolean; icon?: ReactNode; next?: boolean };

/** index: where the step is of the `total` shown. */
export type Nav = { index: number; total: number; back: (() => void) | null; next: () => void };
export const NavContext = createContext<Nav | null>(null);
/** The step being shown, and moves between steps. */
export const useStepNav = () => {
  const nav = useContext(NavContext);
  if (!nav) throw new Error('useStepNav outside onboarding');
  return nav;
};

/** One step's page: where it is of the steps and Later, its title, the body, then Back and the step's one button. */
export function StepView({
  title,
  note,
  primary,
  skip,
  children,
}: {
  title: string;
  /** One line under the title. */
  note?: string;
  primary: Primary;
  /** Skip in Back's place: the step is passed with nothing done. */
  skip?: () => void;
  children?: ReactNode;
}) {
  const narrow = useNarrow();
  const nav = useStepNav();
  const button = useRef<HTMLButtonElement>(null);
  const { next = false } = primary;
  const was = useRef(next);
  useEffect(() => {
    if (next && !was.current) button.current?.focus();
    was.current = next;
  }, [next]);
  return (
    <div className={`flex min-h-0 min-w-0 flex-1 flex-col gap-3 ${narrow ? 'p-4' : 'p-6'}`}>
      <div className="flex items-center justify-between text-xs text-muted">
        <span />
        <button type="button" onClick={closeOnboarding} className="flex items-center gap-1 hover:text-fg">
          Later
          <X size={12} />
        </button>
      </div>
      <div>
        <Dialog.Title className="text-lg font-semibold">{title}</Dialog.Title>
        {note && <p className="text-sm text-muted">{note}</p>}
      </div>
      <div className="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto text-sm">{children}</div>
      <div className="flex items-center gap-2 pt-2">
        {skip ? <Button onClick={skip}>Skip</Button> : nav.back && <Button onClick={nav.back}>Back</Button>}
        <span className="flex-1" />
        <Button
          ref={button}
          variant="primary"
          icon={primary.icon ?? <ArrowRight />}
          iconEnd
          busy={primary.busy}
          disabled={primary.disabled}
          onClick={primary.onClick}
        >
          {primary.label}
        </Button>
      </div>
    </div>
  );
}
