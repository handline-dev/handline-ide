// One onboarding step's page (wide and narrow) and the moves between steps it offers.
import { Dialog } from '@base-ui/react/dialog';
import { ArrowRight, X } from 'lucide-react';
import { createContext, useContext, useEffect, useRef, type ReactNode } from 'react';
import { useNarrow } from '#src/ui/narrow.ts';
import { closeOnboarding } from '#src/onboarding/data/progress.ts';
import { Button } from '#src/ui/Button.tsx';
import { joinWithLink } from '#src/connection/join.tsx';
import { shell } from '#src/shell.ts';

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
        <span>
          {nav.index + 1} of {nav.total}
        </span>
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
        {/* The first step also offers joining a cluster set up on another computer. */}
        {!nav.back && !skip && shell()?.joinCluster && <Button onClick={() => void joinWithLink()}>Join with a link</Button>}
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

/** A choice on a step, as a bordered row: its icon, its name and line; picked, it is outlined and may open what it needs below. */
export function Choice({
  icon,
  name,
  note,
  picked,
  onPick,
  aside,
  children,
}: {
  icon: ReactNode;
  name: ReactNode;
  note?: ReactNode;
  /** A short count at the row's right end. */
  aside?: ReactNode;
  picked: boolean;
  onPick?: () => void;
  children?: ReactNode;
}) {
  return (
    <div className={`flex flex-col rounded-md border ${picked ? 'border-accent bg-selected' : 'border-border'}`}>
      <button
        type="button"
        role="radio"
        aria-checked={picked}
        disabled={!onPick}
        onClick={onPick}
        className={`flex items-center gap-3 px-3 py-2.5 text-left ${picked || !onPick ? '' : 'hover:bg-hover/30'}`}
      >
        <span className="flex size-4 shrink-0 items-center justify-center text-muted [&>svg]:size-4">{icon}</span>
        <span className="flex min-w-0 flex-1 flex-col">
          <span className="text-fg">{name}</span>
          {note && <span className="truncate text-xs text-muted">{note}</span>}
        </span>
        {aside && <span className="shrink-0 text-xs text-muted">{aside}</span>}
      </button>
      {picked && children && <div className="flex flex-col gap-2 px-3 pb-3">{children}</div>}
    </div>
  );
}
