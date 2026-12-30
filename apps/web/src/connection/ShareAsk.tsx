// "Share Mina's MacBook?" over whatever is open, for an owner: closed by its X it waits in Requests and does not open again here.
import { useNameOf } from '@handline/app-data';
import { useEffect, useRef } from 'react';
import { usePersisted } from '#src/persist/kv.ts';
import { ShareAnswers, ShareAskWords } from '#src/requests/ShareAskBody.tsx';
import { useShareAsks } from '#src/requests/ShareAskRows.tsx';
import { PersonFace } from '#src/settings/PersonFace.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';

type Ask = ReturnType<typeof useShareAsks>[number];
const idOf = (a: Ask) => `${a.device}@${a.at}`;
const NONE: string[] = [];

function Window({ ask, close }: { ask: Ask; close: (dismissed: boolean) => void }) {
  const nameOf = useNameOf();
  return (
    <ModalFrame
      title={`Share ${ask.name}?`}
      onClose={() => close(true)}
      footer={<ShareAnswers device={ask.device} answered={() => close(false)} />}
    >
      <div className="flex flex-col gap-3 pb-1">
        <p className="flex items-center gap-2 text-sm">
          <PersonFace name={nameOf(ask.person)} />
          <span className="font-medium">{nameOf(ask.person)}</span>
          <span className="-ml-1 text-muted">asks</span>
        </p>
        <ShareAskWords device={ask.device} name={ask.name} />
      </div>
    </ModalFrame>
  );
}

/** Opens the window for each ask not closed here before, and takes it down once it is answered or withdrawn elsewhere. */
export function ShareAsk() {
  const asks = useShareAsks();
  const [closed, setClosed] = usePersisted('share-asks/closed', NONE);
  const open = useRef(new Map<string, AbortController>());
  useEffect(() => {
    for (const a of asks) {
      const id = idOf(a);
      if (closed.includes(id) || open.current.has(id)) continue;
      const stop = new AbortController();
      open.current.set(id, stop);
      void openModal<boolean>((close) => <Window ask={a} close={close} />, { signal: stop.signal }).then((dismissed) => {
        // Esc and a click outside close it as its X does; one taken down from here was answered elsewhere.
        if (dismissed !== false && !stop.signal.aborted) setClosed((c) => [...c, id]);
      });
    }
    for (const [id, stop] of open.current)
      if (!asks.some((a) => idOf(a) === id)) {
        stop.abort();
        open.current.delete(id);
      }
  }, [asks, closed, setClosed]);
  return null;
}
