import { agoOrDate, count } from '@handline/app-core/shared';
// A folder's worktrees: each worktree, its agent, its size and its pin.
import { Linked } from '#src/ui/Markdown.tsx';
import { bytesText } from '@handline/app-core/devices';
import { useDesks, useNameOf, useWrite } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { Methods, Repo } from '@handline/client';
import { Pin } from 'lucide-react';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';

type Desk = Methods['desks.list']['result']['desks'][number];
const GONE = 'a removed agent';

export function ProjectWorktrees({ repo }: { repo: Repo }) {
  const read = useDesks(repo.path);
  const pin = useWrite('desk.pin');
  const me = useMe();
  const nameOf = useNameOf();
  const all = read.data?.desks ?? [];
  const agentName = (d: Desk) => {
    const id = d.holder || d.last_agent;
    if (!id) return null;
    if (id === 'founder') return 'You';
    const n = nameOf(id);
    return n === GONE ? null : n;
  };
  const named = all
    .filter((d) => agentName(d) != null)
    .sort((a, b) => agentName(a)!.localeCompare(agentName(b)!, undefined, { numeric: true }));
  const removed = all.filter((d) => agentName(d) == null).sort((a, b) => b.last_used - a.last_used);
  const total = all.reduce((n, d) => n + (d.size_bytes ?? 0), 0);
  const keptNote = (d: Desk) => !d.holder && !d.pinned_to && !!d.kept_why;
  const state = (d: Desk) => {
    if (d.holder) return <span className="text-fg">{d.task != null ? <Linked text={`T${d.task}`} /> : ''}</span>;
    if (d.pinned_to === 'removing') return <span className="text-muted">Removing</span>;
    if (d.pinned_to) return <span className="text-muted">Kept for {d.pinned_to === 'founder' ? 'you' : nameOf(d.pinned_to)}</span>;
    const ago = agoOrDate(new Date(d.last_used * 1000).toISOString());
    return <span className="text-muted">{keptNote(d) ? `${ago} · Kept because ${d.kept_why}` : ago}</span>;
  };
  const titleOf = (d: Desk) => (keptNote(d) ? `${d.path}\nKept because ${d.kept_why}` : d.path);
  const row = (d: Desk) => {
    const pinned = !!d.pinned_to && d.pinned_to !== 'removing';
    const flip = () => pin.mutate(pinned ? { desk: d.path } : { desk: d.path, to: me });
    const name = agentName(d);
    return (
      <li key={d.path} className="flex items-center gap-3 border-b border-border px-3 py-2 text-sm last:border-b-0" title={titleOf(d)}>
        <span className="flex w-36 shrink-0 items-center gap-1.5 truncate">
          <span className="flex w-1.5 shrink-0">
            {d.holder && <span className="size-1.5 rounded-full bg-success" aria-label="in use" />}
          </span>
          {name ? <span className="truncate text-fg">{name}</span> : <span className="truncate font-mono text-muted">{d.name}</span>}
        </span>
        <span className="min-w-0 flex-1 truncate">{state(d)}</span>
        <span className="shrink-0 text-xs text-muted tabular-nums">{d.size_bytes == null ? '' : bytesText(d.size_bytes)}</span>
        <button
          type="button"
          aria-pressed={pinned}
          aria-label={pinned ? `Unpin ${d.name}` : `Pin ${d.name} for you`}
          title={pinned ? 'Pinned · kept for you' : 'Pin: keep it for you'}
          disabled={d.pinned_to === 'removing'}
          onClick={flip}
          className={`shrink-0 rounded p-1 hover:bg-hover ${pinned ? 'text-accent' : 'text-muted'}`}
        >
          <Pin size={14} />
        </button>
      </li>
    );
  };
  return (
    <section className="flex flex-col gap-3 border-t border-border pt-3 pb-1 pl-6" aria-label={`Worktrees of ${repo.name}`}>
      <div>
        <h3 className="text-sm font-medium text-fg">Worktrees</h3>
      </div>
      {read.isError && <LoadFailed what="Worktrees" error={read.error} busy={read.isFetching} retry={read.refetch} />}
      {read.data && !all.length && <p className="text-xs text-muted">No worktrees yet</p>}
      {all.length > 0 && (
        <div className="max-h-96 overflow-auto rounded-md border border-border">
          <div className="sticky top-0 border-b border-border bg-surface px-3 py-1.5 text-xs font-medium tracking-wide text-muted uppercase">
            {count(all.length, 'worktree')} · {bytesText(total)}
          </div>
          <ul>{named.map(row)}</ul>
          {removed.length > 0 && (
            <>
              <div className="border-b border-border bg-surface px-3 py-1.5 text-xs text-muted">Removed agents</div>
              <ul>{removed.map(row)}</ul>
            </>
          )}
        </div>
      )}
    </section>
  );
}
