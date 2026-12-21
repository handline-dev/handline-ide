// What an agent asks to hang in the office: a link or a page by its whole address, a picture or a file by its name, the title it gives
// the thing when that says more, where it will hang, and the picture beside a still of that place.
import { hangRow } from '@handline/app-core/requests';
import type { Proposal } from '@handline/client';
import { TriangleAlert } from 'lucide-react';
import type { ReactNode } from 'react';
import { MessageImages } from '#src/chat/MessageImages.tsx';
import { PlaceStill } from '#src/town/mode.tsx';

export function HangAsk({ p, hang }: { p: Proposal; hang: NonNullable<Proposal['hang']> }) {
  const { what, to, title, noPlace, moved, refused } = hangRow(hang, p.state === 'open' ? p.error : null);
  const lost = (hang.kind === 'picture' || hang.kind === 'file') && !hang.file;
  const picture = hang.kind === 'picture' ? hang.file : undefined;
  return (
    <div className="flex flex-col">
      <Line what={what}>
        {to}
        {lost && <span className="text-muted"> · Not kept</span>}
      </Line>
      {title && <Line what="Title">{title}</Line>}
      {hang.place && (
        <Line what="Where">
          {hang.where}
          {moved && (
            <>
              <span className="text-muted"> · </span>
              <Warn>Place changed</Warn>
            </>
          )}
        </Line>
      )}
      {noPlace && (
        <Line what="Where">
          <Warn>{noPlace}</Warn>
        </Line>
      )}
      {(picture || hang.place) && (
        <div className="flex flex-wrap gap-3 py-1 empty:hidden">
          {picture && <MessageImages images={[{ id: picture.id, name: picture.name, mime: picture.mime }]} />}
          <PlaceStill hang={hang} />
        </div>
      )}
      {refused && <p className="py-1 text-danger">{refused}</p>}
    </div>
  );
}

const Warn = ({ children }: { children: ReactNode }) => (
  <span className="text-warning">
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
