import { useKept } from '@handline/app-react';
import { Check, ChevronDown, CircleStop, ListChecks } from 'lucide-react';
import { Button } from '#src/ui/Button.tsx';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { Page } from '#src/ui/Page.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { selectionRoom, WithSelectionBar } from '#src/ui/SelectionBar.tsx';
import { GROUPS, groupOf, groups, totalMemory, useRunning, type Group, type RunningData, type Thing } from '#src/usage/runningData.tsx';
import { RunningRow } from '#src/usage/RunningRows.tsx';

function Heading({
  group,
  things,
  data,
  selecting,
  picked,
  toggle,
}: {
  group: Group;
  things: Thing[];
  data: RunningData;
  selecting: boolean;
  picked: ReadonlySet<string>;
  toggle: () => void;
}) {
  const { Icon, tone, word } = GROUPS[group];
  const free = things.filter((thing) => !data.busy.has(thing.id));
  const all = free.length > 0 && free.every((thing) => picked.has(thing.id));
  return (
    <h2 className="sticky top-0 z-10 flex min-h-10 items-center gap-2 border-b border-border bg-bg px-2 text-sm font-medium">
      {selecting && (
        <input
          aria-label={`Select ${word}`}
          type="checkbox"
          className="size-4 accent-accent"
          checked={all}
          disabled={!free.length}
          ref={(input) => {
            if (input) input.indeterminate = !all && free.some((thing) => picked.has(thing.id));
          }}
          onChange={toggle}
        />
      )}
      <Icon size={16} className={tone} />
      {word}
      <span className="font-normal text-muted tabular-nums">{things.length}</span>
      <span className="flex-1" />
      {group === 'left' && !selecting && (
        <Button
          size="sm"
          icon={<CircleStop />}
          disabled={things.every((thing) => data.busy.has(thing.id))}
          onClick={() => void data.stop(things)}
        >
          Stop all
        </Button>
      )}
      <span className="w-20 text-right font-normal text-muted tabular-nums">{totalMemory(things)}</span>
    </h2>
  );
}

export function Running() {
  const data = useRunning();
  const [chosen, setDevice] = useKept('running:device', '');
  const notSelecting = false;
  const [selecting, setSelecting] = useKept('running:selecting', notSelecting);
  const [kept, setKept] = useKept<string[]>('running:picked', []);
  const picked = new Set(kept);
  const devices = [...new Set(data.things.map((thing) => thing.node))];
  // A device with nothing left on it has no menu entry to leave it by.
  const device = devices.includes(chosen) ? chosen : '';
  const list = data.things.filter((thing) => !device || thing.node === device);
  const selected = list.filter((thing) => picked.has(thing.id) && !data.busy.has(thing.id));
  const toggle = (things: Thing[]) => {
    const next = new Set(picked);
    const remove = things.every((thing) => next.has(thing.id));
    for (const thing of things)
      if (remove) next.delete(thing.id);
      else next.add(thing.id);
    setKept([...next]);
  };
  const done = () => {
    setSelecting(false);
    setKept([]);
  };
  const chooseDevice = (id: string) => {
    setDevice(id);
    setKept([]);
  };
  return (
    <WithSelectionBar
      className="flex-1"
      count={selecting ? selected.length : 0}
      onClear={() => setKept([])}
      onDone={done}
      actions={
        <>
          <span className="px-2 text-muted tabular-nums">{totalMemory(selected)}</span>
          <Button variant="danger" icon={<CircleStop />} onClick={(event) => void data.askStop(event.currentTarget, selected)}>
            Stop {selected.length}
          </Button>
        </>
      }
    >
      <ScrollFade fadeTop={false} className={`min-h-0 flex-1 ${selectionRoom(selecting ? selected.length : 0)}`}>
        <Page className="@container pb-6">
          <div className="flex min-h-12 items-center justify-between">
            {devices.length > 1 ? (
              <Menu
                trigger={
                  <Button variant="ghost" className="-ml-1">
                    {device ? (data.nodes.find((node) => node.id === device)?.name ?? device) : 'All devices'}
                    <ChevronDown />
                  </Button>
                }
              >
                <MenuItem checked={!device} onClick={() => chooseDevice('')}>
                  All devices
                </MenuItem>
                {devices.map((id) => (
                  <MenuItem key={id} checked={device === id} onClick={() => chooseDevice(id)}>
                    {data.nodes.find((node) => node.id === id)?.name ?? id}
                  </MenuItem>
                ))}
              </Menu>
            ) : (
              <span />
            )}
            <Button variant="ghost" icon={selecting ? <Check /> : <ListChecks />} onClick={() => (selecting ? done() : setSelecting(true))}>
              {selecting ? 'Done' : 'Select'}
            </Button>
          </div>
          {data.error && <LoadFailed what="Running" retry={data.retry} error={data.error} busy={data.fetching} />}
          {!data.loading && !data.error && !list.length && <p className="px-2 text-sm text-muted">Nothing running</p>}
          {groups.map((group) => {
            const things = list
              .filter((thing) => groupOf(thing) === group)
              .sort((first, second) => second.memory_bytes - first.memory_bytes);
            return (
              things.length > 0 && (
                <section key={group} className="mb-6">
                  <Heading
                    group={group}
                    things={things}
                    data={data}
                    selecting={selecting}
                    picked={picked}
                    toggle={() => toggle(things.filter((thing) => !data.busy.has(thing.id)))}
                  />
                  {things.map((thing) => (
                    <RunningRow
                      key={thing.id}
                      thing={thing}
                      data={data}
                      selecting={selecting}
                      checked={picked.has(thing.id)}
                      toggle={() => toggle([thing])}
                    />
                  ))}
                </section>
              )
            );
          })}
        </Page>
      </ScrollFade>
    </WithSelectionBar>
  );
}

export function RunningShort({ data, open, close }: { data: RunningData; open: () => void; close: () => void }) {
  return (
    <div className="flex w-96 flex-col gap-2">
      {groups.map((group) => {
        const things = data.things
          .filter((thing) => groupOf(thing) === group)
          .sort((first, second) => second.memory_bytes - first.memory_bytes);
        const { Icon, tone, word } = GROUPS[group];
        return (
          things.length > 0 && (
            <div key={group} className="flex flex-col">
              <div className="flex items-center gap-2 px-2 pt-1 pb-1 text-xs text-muted">
                <Icon size={14} className={tone} />
                <span className="font-medium">{word}</span>
                <span className="tabular-nums">
                  {things.length} · {totalMemory(things)}
                </span>
                {group === 'left' && (
                  <button
                    type="button"
                    disabled={things.every((thing) => data.busy.has(thing.id))}
                    onClick={() => void data.stop(things)}
                    className="ml-auto rounded-sm text-accent hover:underline disabled:opacity-50"
                  >
                    Stop all
                  </button>
                )}
              </div>
              {things.slice(0, 2).map((thing) => (
                <RunningRow key={thing.id} thing={thing} data={data} compact onOpened={close} />
              ))}
            </div>
          )
        );
      })}
      <div className="flex justify-end border-t border-border pt-2">
        <button type="button" onClick={open} className="h-7 px-2 text-sm text-accent hover:underline">
          Show all {data.things.length}
        </button>
      </div>
    </div>
  );
}
