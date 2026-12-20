// A command run's mark, the same on its chat card and its terminal tab: the icon of its state and that icon's colour.
import { Ban, CircleCheck, CircleX, LoaderCircle } from 'lucide-react';

export const RUN_MARK = { running: LoaderCircle, done: CircleCheck, failed: CircleX, stopped: Ban } as const;
export const RUN_MARK_TONE = {
  running: 'text-muted animate-spin motion-reduce:animate-none',
  done: 'text-success',
  failed: 'text-danger',
  stopped: 'text-muted',
} as const;
