// What Yes changes, drawn: the agent's next changes as a row of marks, now and after Yes, an eye where the person looks and a shield
// where the change lands once its checks pass.
import { Eye, ShieldCheck } from 'lucide-react';
import type { useOpenable } from '#src/layout/openable.tsx';

const NEXT = 6;

function Marks({ every }: { every: number }) {
  return (
    <span className="flex gap-1.5">
      {Array.from({ length: NEXT }, (_, i) =>
        every && i % every === 0 ? (
          <Eye key={i} size={16} className="text-accent" aria-label="you look" />
        ) : (
          <ShieldCheck key={i} size={16} className="text-success" aria-label="merges after checks" />
        ),
      )}
    </span>
  );
}

/** `every`: Yes's 1-in-n (0 for none). */
export function OfferPicture({ every, work, settings }: { every: number; work: string; settings: ReturnType<typeof useOpenable> }) {
  return (
    <section className="flex flex-col gap-2">
      <h2 className="text-xs font-medium text-muted">
        Next {NEXT} {work} changes
      </h2>
      <p className="flex items-center gap-4">
        <span className="w-32 text-muted">Now</span>
        <Marks every={1} />
      </p>
      <p className="flex items-center gap-4">
        <span className="w-32 text-muted">After Yes</span>
        <Marks every={every} />
      </p>
      <p className="flex items-center gap-4">
        <span className="w-32 text-muted">After a send back</span>
        <Marks every={1} />
      </p>
      <p className="flex items-center gap-4 text-xs text-muted">
        <span className="flex items-center gap-1">
          <Eye size={12} className="text-accent" /> You look
        </span>
        <span className="flex items-center gap-1">
          <ShieldCheck size={12} className="text-success" /> Merges once checks pass
        </span>
      </p>
      <p className="text-muted">
        <button type="button" {...settings} className="text-accent hover:underline">
          Change it in Review settings
        </button>
      </p>
    </section>
  );
}
