import { ChevronRight } from 'lucide-react';

/** The chevron after a fold's name: right while closed, down while open. */
export function FoldChevron({ open }: { open: boolean }) {
  return <ChevronRight size={14} aria-hidden className={`shrink-0 text-muted transition-transform ${open ? 'rotate-90' : ''}`} />;
}
