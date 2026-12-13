// A set-aside board's own page: its items written after the split, one row per task that opens to its items; checks on a task, its items
// or all of them, and Put back enters the checked ones here. A page, not a modal: a long split leaves hundreds of items.
import { useSetAsideBoard, useWrite } from '@handline/app-data';
import type { Methods } from '@handline/client';
import { ArchiveRestore, ArchiveX, ChevronRight, CircleCheck, ListTodo, MessageSquare, MessagesSquare } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { Button, useAction } from '#src/ui/Button.tsx';
import { Empty } from '#src/ui/Empty.tsx';
import { ListLoading } from '#src/ui/Loading.tsx';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { Input } from '#src/ui/Field.tsx';
import { Page } from '#src/ui/Page.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { SettingsBar } from '#src/settings/SettingsBar.tsx';
import { toast } from '#src/ui/toast.tsx';
import { uuid } from '#src/ui/uuid.ts';
import { clockOrDay } from '#src/format/time.ts';

type Item = Methods['device.set_aside']['result']['items'][number];

const KIND: Record<Item['kind'], { label: string; icon: ReactNode }> = {
  task: { label: 'Task', icon: <ListTodo size={14} /> },
  comment: { label: 'Comment', icon: <MessageSquare size={14} /> },
  done: { label: 'Done', icon: <CircleCheck size={14} /> },
  say: { label: 'Message', icon: <MessagesSquare size={14} /> },
};

const keyOf = (it: Pick<Item, 'kind' | 'id'>) => `${it.kind}:${it.id}`;

/** Items by their task in first-seen order; messages last, under one group. */
function groups(items: Item[]): { key: string; title: string; items: Item[] }[] {
  const by = new Map<string, { key: string; title: string; items: Item[] }>();
  for (const it of items) {
    const key = it.task === undefined ? 'say' : `t${it.task}`;
    const g = by.get(key) ?? { key, title: it.task === undefined ? 'Messages' : (it.task_title ?? `Task ${it.task}`), items: [] };
    g.items.push(it);
    by.set(key, g);
  }
  return [...by.values()].sort((a, b) => Number(a.key === 'say') - Number(b.key === 'say'));
}

type Picked = 'all' | 'some' | 'none';
type Group = ReturnType<typeof groups>[number];

const pickOf = (keys: string[], picked: ReadonlySet<string>): Picked => {
  const n = keys.filter((k) => picked.has(k)).length;
  return n === 0 ? 'none' : n === keys.length ? 'all' : 'some';
};

function Check({ state, label, onChange }: { state: Picked; label: string; onChange: () => void }) {
  return (
    <input
      type="checkbox"
      aria-label={label}
      checked={state === 'all'}
      ref={(box) => {
        if (box) box.indeterminate = state === 'some';
      }}
      onChange={onChange}
      className="size-4 shrink-0 accent-accent"
    />
  );
}

function Item({ it, picked, toggle }: { it: Item; picked: boolean; toggle: () => void }) {
  const k = KIND[it.kind];
  return (
    <label className="flex cursor-pointer items-center gap-2 py-1 pl-12 text-sm">
      <input type="checkbox" checked={picked} onChange={toggle} className="size-4 shrink-0 accent-accent" />
      <span className="shrink-0 text-muted" title={k.label}>
        {k.icon}
      </span>
      <span className="min-w-0 flex-1 truncate">{it.text}</span>
      <span className="shrink-0 text-muted">{it.who}</span>
      <span className="w-14 shrink-0 text-right text-muted tabular-nums">{clockOrDay(it.at)}</span>
    </label>
  );
}

/** One task: its check picks all its items, the row opens them; the counts say what kinds it holds. */
function TaskRow({ g, picked, set }: { g: Group; picked: ReadonlySet<string>; set: (keys: string[], on: boolean) => void }) {
  const [open, setOpen] = useState(false);
  const keys = g.items.map(keyOf);
  const state = pickOf(keys, picked);
  const counts = (Object.keys(KIND) as Item['kind'][])
    .map((kind) => ({ kind, n: g.items.filter((it) => it.kind === kind).length }))
    .filter((c) => c.n > 0);
  const last = g.items.reduce((a, b) => (b.at > a.at ? b : a));
  return (
    <div className="border-b border-border">
      <div className="flex items-center gap-2 py-2 text-sm">
        <Check state={state} label={`Pick ${g.title}`} onChange={() => set(keys, state !== 'all')} />
        <button type="button" onClick={() => setOpen(!open)} className="flex min-w-0 flex-1 items-center gap-2 text-left">
          <ChevronRight size={14} className={`shrink-0 text-muted transition-transform ${open ? 'rotate-90' : ''}`} />
          <span className="min-w-0 flex-1 truncate font-medium">{g.title}</span>
          {counts.map((c) => (
            <span key={c.kind} className="flex shrink-0 items-center gap-1 text-muted tabular-nums" title={KIND[c.kind].label}>
              {KIND[c.kind].icon}
              {c.n}
            </span>
          ))}
          <span className="w-14 shrink-0 text-right text-muted tabular-nums">{clockOrDay(last.at)}</span>
        </button>
      </div>
      {open && (
        <div className="pb-2">
          {g.items.map((it) => (
            <Item key={keyOf(it)} it={it} picked={picked.has(keyOf(it))} toggle={() => set([keyOf(it)], !picked.has(keyOf(it)))} />
          ))}
        </div>
      )}
    </div>
  );
}

export function SetAsideBoard({ device, name, back }: { device: string; name: string; back: () => void }) {
  const q = useSetAsideBoard(device);
  const putBack = useWrite('device.put_back');
  const call = useAction();
  const [picked, setPicked] = useState<ReadonlySet<string>>(new Set());
  const [find, setFind] = useState('');
  const items = q.data?.items ?? [];
  const needle = find.trim().toLowerCase();
  const shown = needle ? items.filter((it) => `${it.task_title ?? ''} ${it.text}`.toLowerCase().includes(needle)) : items;
  const all = shown.map(keyOf);
  const set = (keys: string[], on: boolean) =>
    setPicked((was) => {
      const next = new Set(was);
      for (const k of keys) {
        if (on) next.add(k);
        else next.delete(k);
      }
      return next;
    });
  const go = () =>
    void call.go(async () => {
      const chosen = items.filter((it) => picked.has(keyOf(it))).map(({ kind, id }) => ({ kind, id }));
      const r = await putBack.mutateAsync({ device, items: chosen, request_id: uuid() });
      toast(`${r.put.length} put back`);
      for (const f of r.refused)
        toast(`${KIND[f.kind as Item['kind']]?.label ?? f.kind} not put back: ${f.why ?? ''}`, { tone: 'warning' });
      setPicked(new Set());
      await q.refetch();
    });
  const state = pickOf(all, picked);
  return (
    <ScrollFade keep={`settings-set-aside-${device}`} className="min-h-0 flex-1">
      <Page>
        <div className="flex flex-col gap-3 pb-8 pt-3">
          <SettingsBar
            title={`Set aside on ${name}`}
            icon={<ArchiveX size={16} className="shrink-0 text-warning" />}
            back={back}
            backTo="Devices"
          />
          {q.isPending ? (
            <ListLoading rows={6} />
          ) : q.isError ? (
            <LoadFailed what="the set-aside board" error={q.error} retry={() => void q.refetch()} busy={q.isFetching} />
          ) : items.length === 0 ? (
            <Empty text="Nothing to put back" />
          ) : (
            <div className="flex flex-col">
              <div className="sticky top-0 z-10 flex items-center gap-2 border-b border-border bg-bg py-2 text-sm">
                <Check state={state} label="Pick all" onChange={() => set(all, state !== 'all')} />
                <span className="flex-1 whitespace-nowrap text-muted tabular-nums">
                  {picked.size > 0 ? `${picked.size} of ${items.length} items` : `${items.length} items`}
                </span>
                <div className="w-56">
                  <Input
                    placeholder="Find"
                    aria-label="Find in the set-aside board"
                    value={find}
                    onChange={(e) => setFind(e.target.value)}
                  />
                </div>
                <Button variant="primary" icon={<ArchiveRestore />} busy={call.busy} disabled={picked.size === 0} onClick={go}>
                  Put back
                </Button>
              </div>
              {groups(shown).map((g) => (
                <TaskRow key={g.key} g={g} picked={picked} set={set} />
              ))}
            </div>
          )}
        </div>
      </Page>
    </ScrollFade>
  );
}
