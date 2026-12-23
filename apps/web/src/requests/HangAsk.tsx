// What an agent asks to hang in the office: a link or a page by its whole address, a picture or a file by its name, the title it gives
// the thing when that says more, where it will hang, and the picture beside a still of that place.
import { hangRow } from '@handline/app-core/requests';
import type { Proposal } from '@handline/client';
import { useKept } from '@handline/app-react';
import { ArrowUpRight, TriangleAlert } from 'lucide-react';
import type { ReactNode } from 'react';
import { MessageImages } from '#src/chat/MessageImages.tsx';
import { useCluster, spaceOf } from '#src/connection/clusters.tsx';
import { setAppMode, useInTown } from '#src/layout/appMode.ts';
import { PlaceStill, seekInTown } from '#src/town/mode.tsx';

/** The still starts small; a person's choice of large is kept. */
const SMALL_FIRST = false;

export function HangAsk({ p, hang }: { p: Proposal; hang: NonNullable<Proposal['hang']> }) {
  const { what, to, title, noPlace, moved, refused } = hangRow(hang, p.state === 'open' ? p.error : null);
  const lost = (hang.kind === 'picture' || hang.kind === 'file') && !hang.file;
  const picture = hang.kind === 'picture' ? hang.file : undefined;
  // Small first, beside the rows; the choice to see it large is kept for the next card.
  const [large, setLarge] = useKept('hang-still:large', SMALL_FIRST);
  const rows = (
    <div className="flex min-w-0 flex-1 flex-col">
      <Line what={what}>
        {to}
        {lost && <span className="text-muted"> · Not kept</span>}
      </Line>
      {title && <Line what="Title">{title}</Line>}
      {hang.place && !large && (
        <Line what="Where">
          {hang.where}
          {moved && (
            <>
              <span className="text-muted"> · </span>
              <Warn>{moved}</Warn>
            </>
          )}
        </Line>
      )}
      {hang.place && large && moved && (
        <Line what="Where">
          <Warn>{moved}</Warn>
        </Line>
      )}
      {noPlace && (
        <Line what="Where">
          <span className="flex flex-wrap items-center gap-x-3">
            <Warn>{noPlace.said}</Warn>
            {noPlace.inTown && <OpenTown workspace={hang.workspace} />}
          </span>
        </Line>
      )}
      {hang.place && !large && (
        <div className="py-1">
          <OpenTown workspace={hang.workspace} />
        </div>
      )}
    </div>
  );
  const still = hang.place ? <PlaceStill hang={hang} large={large} onToggle={() => setLarge(!large)} /> : null;
  return (
    <div className="flex flex-col">
      {picture && (
        <div className="py-1">
          <MessageImages images={[{ id: picture.id, name: picture.name, mime: picture.mime }]} />
        </div>
      )}
      {large ? (
        <>
          {rows}
          {still}
          {hang.place && (
            <div className="py-1">
              <OpenTown workspace={hang.workspace} />
            </div>
          )}
        </>
      ) : (
        <div className="flex items-start gap-3">
          {still}
          {rows}
        </div>
      )}
      {refused && <p className="py-1 text-danger">{refused}</p>}
    </div>
  );
}

/** Town, at the building of `workspace` (from a chat, in the office of its agent); nothing in Town itself. */
function OpenTown({ workspace }: { workspace: string }) {
  const cluster = useCluster();
  const inTown = useInTown();
  if (inTown) return null;
  const open = () => {
    seekInTown(spaceOf(cluster, workspace));
    setAppMode('town');
  };
  return (
    <button type="button" onClick={open} className="flex items-center gap-1 text-accent hover:underline">
      Open in Town
      <ArrowUpRight size={14} aria-hidden />
    </button>
  );
}

const Warn = ({ children }: { children: ReactNode }) => (
  <span className="text-warning-text">
    <TriangleAlert size={12} className="mr-1 inline" aria-hidden />
    {children}
  </span>
);

function Line({ what, children }: { what: string; children: ReactNode }) {
  return (
    <div className="flex min-h-7 items-start gap-2 py-1">
      <span className="w-18 shrink-0 text-muted">{what}</span>
      <span className="min-w-0 flex-1 wrap-anywhere text-fg">{children}</span>
    </div>
  );
}
