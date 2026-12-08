// How a run request ended, as its mark: the same shape and colour wherever it is said (its chat card, Requests).
import type { RunOutcome } from '@handline/app-core/shared';
import { Ban, CircleCheck, CircleX, LoaderCircle, Minus } from 'lucide-react';

const MARK: Record<RunOutcome['mark'], typeof Ban> = {
  ok: CircleCheck,
  fail: CircleX,
  denied: Ban,
  running: LoaderCircle,
  other: Minus,
};
const TONE: Record<RunOutcome['mark'], string> = {
  ok: 'text-success',
  fail: 'text-danger',
  denied: 'text-muted',
  running: 'text-muted animate-spin motion-reduce:animate-none',
  other: 'text-muted',
};

export function RunMark({ mark }: { mark: RunOutcome['mark'] }) {
  const Mark = MARK[mark];
  return <Mark size={14} aria-hidden className={`shrink-0 ${TONE[mark]}`} />;
}
