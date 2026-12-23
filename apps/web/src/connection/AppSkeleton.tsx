// The app's frame drawn empty while the page waits to connect, in the mode the app was left in: the IDE's panes or Town's picture.
import type { ReactNode } from 'react';
import { inTown } from '#src/layout/appMode.ts';

const Bar = ({ w }: { w: number }) => <div className="h-3.5 rounded-sm bg-border" style={{ width: `${w}%` }} />;

/** `children` (why it waits) sits in the main pane. */
export function AppSkeleton({ children }: { children?: ReactNode }) {
  const why = children && <div className="absolute inset-x-0 top-1/4 flex justify-center">{children}</div>;
  return (
    <div aria-busy aria-label="Loading" className="flex h-full flex-col">
      {inTown() ? <TownFrame>{why}</TownFrame> : <IdeFrame>{why}</IdeFrame>}
      <div className="h-7 shrink-0 animate-pulse border-t border-border bg-surface" />
    </div>
  );
}

function IdeFrame({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-0 flex-1">
      <div className="flex w-60 shrink-0 animate-pulse flex-col gap-3 border-r border-border bg-surface px-4 pt-14">
        {[45, 55, 40].map((w, i) => (
          <Bar key={i} w={w} />
        ))}
        <div className="my-2 h-px bg-border" />
        {[60, 70, 50, 65, 55, 60, 45].map((w, i) => (
          <div key={i} className="flex items-center gap-2">
            <div className="size-3.5 shrink-0 rounded-full bg-border" />
            <Bar w={w} />
          </div>
        ))}
      </div>
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex h-10 shrink-0 animate-pulse items-center gap-2 border-b border-border px-3">
          <div className="h-6 w-20 rounded-md bg-border" />
          <div className="h-6 w-16 rounded-md bg-border/60" />
        </div>
        <div className="relative flex min-h-0 flex-1 flex-col justify-end gap-4 px-8 pb-6">
          <div className="flex animate-pulse flex-col gap-4">
            <div className="ml-auto h-10 w-1/3 rounded-xl bg-border/60" />
            <div className="flex flex-col gap-2">
              <Bar w={70} />
              <Bar w={55} />
            </div>
            <div className="ml-auto h-10 w-1/4 rounded-xl bg-border/60" />
            <div className="h-24 rounded-xl border border-border" />
          </div>
          {children}
        </div>
      </div>
    </div>
  );
}

/** The first run's picture of Town, blurred: its agents are an example's, not the person's. */
function TownFrame({ children }: { children: ReactNode }) {
  return (
    <div className="relative min-h-0 flex-1 overflow-hidden">
      <img
        src={`${import.meta.env.BASE_URL}first/town.png`}
        alt=""
        className="size-full scale-105 animate-pulse object-cover opacity-40 blur-sm motion-reduce:animate-none"
      />
      {children}
    </div>
  );
}
