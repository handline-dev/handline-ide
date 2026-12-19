// The first Listen on this Mac: what Listen does, the voice and speed (the Voice popover's own body as a radio), and the natural
// voice's licence and download, before the message is read.
import { Download, Volume2 } from 'lucide-react';
import { useState } from 'react';
import { shell } from '#src/shell.ts';
import { Body } from '#src/chat/voice/VoicePicker.tsx';
import { useNatural, type Natural } from '#src/chat/voice/voice.ts';
import licence from '#src/chat/voice/natural-licence.txt?raw';
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { toast } from '#src/ui/toast.tsx';
import { ModalFrame, openModal, type Close } from '#src/ui/modal.tsx';

const GENERATED = 'Natural voice · computer-generated'; // copy-ok: the licence asks for these words

/** Opens the setup; resolves with the voice to read in, the system voice when it is dismissed. Marks this Mac as asked. */
let open: Promise<Natural['voice']> | null = null;
export function setUpVoice(): Promise<Natural['voice']> {
  open ??= openModal<Natural['voice']>((close) => <Setup close={close} />)
    .then(async (v) => {
      const voice = v ?? 'system';
      toast('Right-click Listen to change the voice', { icon: <Volume2 size={16} className="text-accent" /> });
      await shell()?.voice?.setNatural({ voice, asked: true });
      return voice;
    })
    .finally(() => (open = null));
  return open;
}

function Setup({ close }: { close: Close<Natural['voice']> }) {
  const n = useNatural();
  const v = shell()?.voice;
  const [choice, choose] = useState<Natural['voice']>(!n?.available ? 'system' : n.voice !== 'system' ? n.voice : 'F1');
  const [reading, setReading] = useState(false);
  if (!n || !v) return null;
  const m = n.model;
  const model = (what: 'download' | 'cancel' | 'remove') => void v.naturalModel(what);
  const ready = choice === 'system' || m.state === 'ready';
  const share = m.state === 'downloading' && m.total ? m.got / m.total : 0;
  const primary = ready ? (
    <Button variant="primary" icon={<Volume2 />} autoFocus onClick={() => close(choice)}>
      Listen
    </Button>
  ) : m.state === 'downloading' ? (
    <Button variant="primary" icon={<Spinner />} progress={share}>
      Downloading {Math.round(share * 100)}%
    </Button>
  ) : (
    <Button variant="primary" icon={<Download />} autoFocus onClick={() => model('download')}>
      {m.state === 'failed' ? 'Try again' : 'Agree and download'}
    </Button>
  );
  return (
    <ModalFrame
      title={
        <span className="flex items-center gap-2">
          <Volume2 size={18} className="text-accent" />
          Listen to messages
        </span>
      }
      footer={
        <>
          {!ready && (
            <button
              type="button"
              onClick={() => close()}
              className="mr-auto text-sm text-muted outline-none hover:underline focus-visible:underline"
            >
              Skip (use system voice)
            </button>
          )}
          {primary}
        </>
      }
    >
      <Body n={n} set={(p) => v.setNatural(p)} model={model} setup={{ choice, choose }} />
      {n.available && m.state !== 'ready' && (
        <p className="pt-3 text-xs text-muted">
          {GENERATED} ·{' '}
          <button type="button" onClick={() => setReading((r) => !r)} className="underline hover:text-fg">
            Licence
          </button>
        </p>
      )}
      {reading && m.state !== 'ready' && (
        <pre className="mt-2 max-h-60 overflow-auto font-mono text-xs whitespace-pre text-muted">{licence}</pre>
      )}
    </ModalFrame>
  );
}
