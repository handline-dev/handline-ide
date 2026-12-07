import { Ago } from '#src/ui/Ago.tsx';
import { ownerOf } from '@handline/app-core/shared';
import { type ActivityItem } from '@handline/app-core/tasks';
import { useDirectory } from '@handline/app-data';
import { Check } from 'lucide-react';
import { Who } from '#src/ui/Who.tsx';

/** Under a founder's comment: each agent it was told to that read it, and when ("legacy read it 09:34"); one still waiting says so.
 */
export function ReadBy({ readers }: { readers?: ActivityItem['readers'] }) {
  const dir = useDirectory();
  // A temp reads as its agent: the two are one line, read once either has read it.
  const one = new Map<string, NonNullable<ActivityItem['readers']>[number]>();
  for (const r of readers ?? []) {
    const k = ownerOf(dir, r.agent);
    const had = one.get(k);
    if (!had || (had.state !== 'read' && r.state === 'read')) one.set(k, { ...r, agent: k });
  }
  return (
    <div className="flex flex-col text-xs text-muted">
      {[...one.values()].map((r) => (
        <span key={r.agent}>
          <span className="flex items-center gap-1 pt-1">
            {r.state === 'read' && <Check size={12} className="text-success" />}
            <Who k={r.agent} />
            {r.state === 'read' ? (
              <>
                {' read it'}
                {r.at && (
                  <>
                    {' '}
                    <Ago at={r.at} />
                  </>
                )}
              </>
            ) : r.state === 'held' ? (
              ' gets it with its next digest'
            ) : (
              ' has not read it yet'
            )}
          </span>
        </span>
      ))}
    </div>
  );
}
