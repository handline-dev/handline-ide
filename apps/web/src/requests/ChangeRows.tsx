// A proposal's change lines as a person reads them: what changes, the old value struck through when the line names it, an arrow,
// the new. The chat's proposal card and the Requests pane draw the same rows.
import { changeRows } from '@handline/app-core';
import { useNameOf } from '@handline/app-data';
import { ArrowRight } from 'lucide-react';

/** `place`: the workspace (or `machine`) a rules change is for, said as the first row. */
export function ChangeRows({ diff, kind, place }: { diff: string; kind?: string; place?: string }) {
  const nameOf = useNameOf();
  // A value that is one agent (a rule's Lands by) reads as its name, whatever form of key the line kept.
  const named = (v: string) => v.replace(/^<@(.+)>$/, (_, k: string) => nameOf(k));
  return (
    <div className="flex flex-col gap-1">
      {place && (
        <p className="text-xs text-muted">
          Rules of <span className="text-fg">{place === 'machine' ? 'this machine (default)' : nameOf(place)}</span>
        </p>
      )}
      <div className="flex flex-col divide-y divide-border rounded-md border border-border">
        {changeRows(diff, kind).map((r, k) =>
          'text' in r ? (
            <p key={k} className="px-3 py-2 text-fg">
              {r.text}
            </p>
          ) : (
            <p key={k} className="flex flex-wrap items-center gap-2 px-3 py-2">
              <span className="w-40 shrink-0 text-muted">{r.what}</span>
              {r.from && <span className="text-muted line-through">{named(r.from)}</span>}
              {r.from && <ArrowRight size={14} className="text-muted" />}
              {!r.from && <span className="text-muted">set to</span>}
              <span className="font-medium text-fg">{named(r.to)}</span>
            </p>
          ),
        )}
      </div>
    </div>
  );
}
