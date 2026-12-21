// A person's face where no picture is kept: their initials in a ring, as the People list and its previews draw it.
import { initials } from '#src/settings/data/people.ts';

/** `you`: the person using the app, ringed in the accent wherever they are named; `here`: a green dot, they have the app open now. */
export function PersonFace({ name, you = false, here = false }: { name: string; you?: boolean; here?: boolean }) {
  const face = <Initials name={name} you={you} />;
  if (!here) return face;
  return (
    <span className="relative shrink-0">
      {face}
      <HereDot className="absolute -right-0.5 -bottom-0.5 ring-2 ring-bg" />
    </span>
  );
}

/** The green dot of a person who has the app open now. `className` places it. */
export function HereDot({ className = '' }: { className?: string }) {
  return <span role="img" aria-label="Here now" title="Here now" className={`size-2.5 shrink-0 rounded-full bg-success ${className}`} />;
}

function Initials({ name, you }: { name: string; you: boolean }) {
  return (
    <span
      aria-hidden
      className={`grid size-7 shrink-0 place-items-center rounded-full border text-xs ${you ? 'border-accent text-accent ring-1 ring-accent' : 'border-border text-muted'}`}
    >
      {initials(name) || '?'}
    </span>
  );
}

/** Beside the name of the person using the app, wherever they are named. */
export function YouBadge() {
  return <span className="shrink-0 rounded bg-accent/15 px-1.5 text-xs text-accent">You</span>;
}

/** How a person's row will read: their face, name and the @handle their name makes. */
export function PersonPreview({ name, handle }: { name: string; handle: string }) {
  return (
    <span className="flex items-center gap-2 text-sm">
      <PersonFace name={name} you />
      <span className="font-medium">{name}</span>
      <span className="text-muted">@{handle}</span>
      <YouBadge />
    </span>
  );
}
