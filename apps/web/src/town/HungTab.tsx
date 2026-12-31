// What hangs on an office's board, as a list in a tab or the nearby window (`hung:<workspace>/<piece>`).
import { saidNo, useFeed, useRead } from '@handline/app-data';
import { useOpenable } from '#src/layout/openable.tsx';
import { KIND } from '#src/town/HangPanel.tsx';
import { opensOf, titleOf, type Pin } from '#src/town/pins.ts';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { LinesLoading } from '#src/ui/Loading.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';

export function HungTab({ at }: { at: string }) {
  const [workspace, piece] = at.split('/');
  useFeed('office');
  const read = useRead('office.get', { workspace });
  const pins = read.data?.layout?.pieces.find((p) => p.id === piece)?.pins ?? [];
  if (!read.data)
    return (
      <div className="flex-1 p-4">
        {saidNo(read) || read.isError ? (
          <LoadFailed what="Board" error={read.error} retry={read.refetch} busy={read.isFetching} />
        ) : (
          <LinesLoading label="Loading the board" />
        )}
      </div>
    );
  if (!pins.length) return <p className="m-auto text-sm text-muted">Nothing hung</p>;
  return (
    <ScrollFade keep={`hung:${at}`} className="h-full flex-1">
      <div className="flex flex-col p-2 text-sm">
        {pins.map((pin) => (
          <Row key={pin.id} pin={pin} />
        ))}
      </div>
    </ScrollFade>
  );
}

function Row({ pin }: { pin: Pin }) {
  const { icon: Icon } = KIND[pin.kind];
  const opens = useOpenable(opensOf(pin));
  return (
    <button
      type="button"
      data-enter-row
      {...opens}
      className="flex h-9 items-center gap-2 rounded-md px-2 text-left text-fg outline-none hover:bg-hover focus-visible:ring-2 focus-visible:ring-accent"
    >
      <Icon size={14} className="shrink-0 text-muted" />
      <span className="truncate">{titleOf(pin)}</span>
    </button>
  );
}
