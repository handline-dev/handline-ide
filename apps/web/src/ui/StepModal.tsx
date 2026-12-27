import { ArrowRight } from 'lucide-react';
import { useSize } from '#src/ui/useSize.ts';
import { AnimatePresence, motion, useReducedMotion } from 'framer-motion';
import type { LucideIcon } from 'lucide-react';
import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { Button } from '#src/ui/Button.tsx';
import { FailureCard, type Failure } from '#src/ui/FailureCard.tsx';
import { LeavesWhole } from '#src/ui/Grow.tsx';
import { ModalFrame } from '#src/ui/modal.tsx';

export type StepAction = { label: string; onClick: () => void; disabled?: boolean; busy?: boolean; icon?: ReactNode };
export type Step = {
  body: ReactNode;
  /** This page's title in the fixed header; the modal's own when left out. */
  title?: ReactNode;
  /** The page draws its own footer and error line, with <StepPart>, into the fixed footer: no Back or Next from here. */
  own?: boolean;
  /** The last page: a large icon over what came of it, no buttons, and the modal closes by itself a moment later. */
  finish?: { icon: LucideIcon; tone?: 'success' | 'warning' };
  /** Bottom left. */
  back?: StepAction;
  /** Bottom right: the primary button (Next, Done). */
  next?: StepAction;
};

type Slots = { footer: HTMLElement | null; error: HTMLElement | null };
const SlotsContext = createContext<Slots>({ footer: null, error: null });
/** The page showing now; a page that is sliding out reads it too, so it stops drawing into the footer at once. */
const ShownContext = createContext(0);
const OwnContext = createContext(0);

/** A page's own footer buttons and error card, drawn into the modal's fixed footer while the page is the one shown. Its children are the page. */
export function StepPart({ footer, error, children }: { footer: ReactNode; error?: Failure | null; children: ReactNode }) {
  const slots = useContext(SlotsContext);
  const live = useContext(ShownContext) === useContext(OwnContext);
  return (
    <>
      {live && slots.footer && createPortal(footer, slots.footer)}
      {live && slots.error && error && createPortal(<FailureCard failure={error} />, slots.error)}
      {children}
    </>
  );
}

/** A modal that is one flow: `step` picks the page. The header and footer stay; their words change at once with the page, and only
 * the page between them slides (forward: out to the left, in from the right; Back: the reverse) while the frame grows or shrinks to
 * its height. Back sits bottom left and the page's main action bottom right. */
export function StepModal({
  title,
  description,
  size = 'lg',
  onClose,
  step,
  steps,
}: {
  title: ReactNode;
  description?: ReactNode;
  size?: 'sm' | 'md' | 'lg' | 'xl';
  onClose: () => void;
  step: number;
  steps: Step[];
}) {
  const still = useReducedMotion();
  const [page, setPage] = useState<HTMLDivElement | null>(null);
  const height = useSize<HTMLDivElement, number | 'auto'>(page, (el) => el.offsetHeight, 'auto');
  const [seen, setSeen] = useState(step);
  const [dir, setDir] = useState(1);
  if (step !== seen) {
    setSeen(step);
    setDir(step > seen ? 1 : -1);
  }
  const { back, next, finish } = steps[step];
  const closing = useRef(onClose);
  useEffect(() => void (closing.current = onClose));
  const finished = !!finish;
  useEffect(() => {
    if (!finished) return;
    const t = setTimeout(() => closing.current(), FINISH_MS);
    return () => clearTimeout(t);
  }, [finished]);
  const [footerSlot, setFooterSlot] = useState<HTMLElement | null>(null);
  const [errorSlot, setErrorSlot] = useState<HTMLElement | null>(null);
  const slots: Slots = { footer: footerSlot, error: errorSlot };
  const duration = still ? 0 : 0.3;
  const own = steps[step].own;
  return (
    <ModalFrame
      title={steps[step].title ?? title}
      description={description}
      size={size}
      bleed
      onClose={onClose}
      footer={
        finish ? undefined : own ? (
          <div className="flex w-full flex-col gap-3">
            <div ref={setErrorSlot} />
            <div ref={setFooterSlot} className="flex w-full items-center gap-2" />
          </div>
        ) : (
          <div className="flex w-full justify-between gap-2">
            {back ? (
              <Button onClick={back.onClick} disabled={back.disabled}>
                {back.label}
              </Button>
            ) : (
              <span />
            )}
            {next && (
              <Button
                variant="primary"
                icon={next.icon ?? <ArrowRight />}
                iconEnd
                onClick={next.onClick}
                disabled={next.disabled}
                busy={next.busy}
              >
                {next.label}
              </Button>
            )}
          </div>
        )
      }
    >
      <SlotsContext.Provider value={slots}>
        <ShownContext.Provider value={step}>
          <motion.div
            animate={{ height }}
            initial={false}
            transition={{ duration, ease: 'easeInOut' }}
            className="relative overflow-hidden"
          >
            <AnimatePresence initial={false} mode="popLayout" custom={dir}>
              <motion.div
                key={step}
                ref={setPage}
                custom={dir}
                variants={{
                  in: (d: number) => ({ x: still ? 0 : `${100 * d}%` }),
                  on: { x: 0 },
                  out: (d: number) => ({ x: still ? 0 : `${-100 * d}%` }),
                }}
                initial="in"
                animate="on"
                exit="out"
                transition={{ duration, ease: 'easeInOut' }}
                className="px-4"
              >
                <OwnContext.Provider value={step}>
                  <LeavesWhole>{finish ? <Finished {...finish}>{steps[step].body}</Finished> : steps[step].body}</LeavesWhole>
                </OwnContext.Provider>
              </motion.div>
            </AnimatePresence>
          </motion.div>
        </ShownContext.Provider>
      </SlotsContext.Provider>
    </ModalFrame>
  );
}

/** How long the last page stays before the modal closes by itself. */
const FINISH_MS = 2500;

function Finished({ icon: Icon, tone = 'success', children }: { icon: LucideIcon; tone?: 'success' | 'warning'; children: ReactNode }) {
  return (
    <div role="status" className="flex flex-col items-center gap-3 py-6 text-center text-sm text-fg">
      <Icon size={48} strokeWidth={1.5} className={tone === 'success' ? 'text-success' : 'text-warning-text'} />
      {children}
    </div>
  );
}
