// What an agent asks to hang in the office: a link or a page by its whole address, a picture or a file by its name, and the picture.
import { hangRow } from '@handline/app-core/requests';
import type { Proposal } from '@handline/client';
import { MessageImages } from '#src/chat/MessageImages.tsx';

export function HangAsk({ hang, error }: { hang: NonNullable<Proposal['hang']>; error?: string | null }) {
  const { what, to } = hangRow(hang);
  const lost = (hang.kind === 'picture' || hang.kind === 'file') && !hang.file;
  const picture = hang.kind === 'picture' ? hang.file : undefined;
  return (
    <div className="flex flex-col">
      <div className="flex min-h-7 items-start gap-2 py-1">
        <span className="w-18 shrink-0 text-muted">{what}</span>
        <span className="min-w-0 flex-1 wrap-anywhere text-fg">
          {to}
          {lost && <span className="text-muted"> · Not kept</span>}
        </span>
      </div>
      {picture && (
        <div className="py-1">
          <MessageImages images={[{ id: picture.id, name: picture.name, mime: picture.mime }]} />
        </div>
      )}
      {error && <p className="py-1 text-danger">{error}</p>}
    </div>
  );
}
