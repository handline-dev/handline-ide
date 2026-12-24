// The account rows while the list loads: each the shape and height of a real row (Usage's AccountRows over AccountFacts), so nothing
// under them moves when the read lands.
import { Fragment } from 'react';
import { ToolHeading } from '#src/usage/ToolMark.tsx';
import { useMachines } from '#src/connection/PlaceWord.tsx';

/** One bar's cell: its name and figure, the bar, its foot line. */
function BarCell() {
  return (
    <div className="flex min-w-24 flex-1 flex-col gap-1">
      <span className="flex h-4 items-center">
        <span className="h-2.5 w-12 rounded-sm bg-surface" />
      </span>
      <span className="h-1.5 rounded-full bg-surface" />
      <span className="flex h-4 items-center">
        <span className="h-2.5 w-16 rounded-sm bg-surface" />
      </span>
    </div>
  );
}

/** As many rows of each tool as the list had the last time it was read. */
export function AccountsLoading({ groups }: { groups: { vendor: string; rows: number }[] }) {
  // A row names its machines only when there are several (MachineChips).
  const many = useMachines().many;
  return (
    <div className="@container flex flex-col" aria-busy="true" aria-label="Loading">
      {groups.map((g) => (
        <Fragment key={g.vendor}>
          {groups.length > 1 && (
            <div className="px-4">
              <ToolHeading vendor={g.vendor} />
            </div>
          )}
          {Array.from({ length: g.rows }, (_, i) => (
            <div key={i} className="border-b border-border px-4">
              <div className="flex animate-pulse flex-col gap-2 py-3 @md:flex-row @md:items-center @md:gap-x-6">
                <div className="@container min-w-0 flex-1 pr-16 @md:pr-0">
                  <div className="flex min-w-0 flex-1 flex-col gap-3 @md:flex-row @md:items-center @md:gap-6">
                    <div className="flex flex-col @md:w-48 @md:shrink-0">
                      <span className="flex h-5 items-center">
                        <span className="h-3 w-24 rounded-sm bg-surface" />
                      </span>
                      <span className="flex h-4 items-center">
                        <span className="h-2.5 w-36 rounded-sm bg-surface" />
                      </span>
                    </div>
                    {many && <span className="h-5 w-14 shrink-0 rounded bg-surface" />}
                    <div className="flex min-w-0 flex-1 flex-wrap gap-x-4 gap-y-2">
                      <BarCell />
                      <BarCell />
                      <div className="flex min-w-24 flex-1 flex-col gap-2">
                        <span className="flex h-4 items-center">
                          <span className="h-2.5 w-12 rounded-sm bg-surface" />
                        </span>
                        <span className="size-6 rounded-full bg-surface" />
                      </div>
                    </div>
                  </div>
                </div>
                <span className="hidden size-7 shrink-0 @md:block" />
              </div>
            </div>
          ))}
        </Fragment>
      ))}
    </div>
  );
}
