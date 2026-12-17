// The marks of what runs beside the agents, the size of a workspace's: Handline's own, and the rest of the machine.
import { AppWindow } from 'lucide-react';

export function PartMark({ part }: { part: 'Handline' | 'Other' }) {
  if (part === 'Handline') return <img aria-hidden src={`${import.meta.env.BASE_URL}favicon.svg`} alt="" className="size-4 shrink-0" />;
  return (
    <span aria-hidden className="inline-flex size-4 shrink-0 items-center justify-center rounded-sm bg-surface text-muted">
      <AppWindow size={11} />
    </span>
  );
}
