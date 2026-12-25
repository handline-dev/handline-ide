// How something the person was asked ended, where its buttons were: a mark, the words, and when.
import { clockTime } from '@handline/app-core/shared';
import type { LucideIcon } from 'lucide-react';
import { Ago } from '#src/ui/Ago.tsx';

export function Ended({ icon: Icon, said, at, ok = false }: { icon: LucideIcon; said: string; at?: string | null; ok?: boolean }) {
  return (
    <span className="flex min-h-7 items-center gap-1 text-xs text-muted">
      <Icon size={12} className={`shrink-0 ${ok ? 'text-success' : ''}`} />
      <span className="min-w-0 break-words">{said}</span>
      {at && (
        <>
          {' · '}
          <time dateTime={at} title={clockTime(at)} className="whitespace-nowrap">
            <Ago at={at} />
          </time>
        </>
      )}
    </span>
  );
}
