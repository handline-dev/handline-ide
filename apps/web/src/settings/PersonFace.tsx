// A person's face where no picture is kept: their initials in a ring, as the People list and its previews draw it.
import { initials } from '#src/settings/data/people.ts';

export function PersonFace({ name }: { name: string }) {
  return (
    <span aria-hidden className="grid size-7 shrink-0 place-items-center rounded-full border border-border text-xs text-muted">
      {initials(name) || '?'}
    </span>
  );
}

/** How a person's row will read: their face, name and the @handle their name makes. */
export function PersonPreview({ name, handle }: { name: string; handle: string }) {
  return (
    <span className="flex items-center gap-2 text-sm">
      <PersonFace name={name} />
      <span className="font-medium">{name}</span>
      <span className="text-muted">@{handle}</span>
      <span className="rounded border border-border px-1.5 text-xs text-muted">You</span>
    </span>
  );
}
