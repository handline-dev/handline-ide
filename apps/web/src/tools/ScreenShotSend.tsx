// The screen tab's Screenshot, as the web tab's: the frame now, to mark up and send to the agent's chat.
import type { ScreenFrame } from '@handline/client';
import { Camera } from 'lucide-react';
import { useState } from 'react';
import { toChat } from '#src/chat/toChat.ts';
import { chatOf } from '#src/layout/kinds.tsx';
import { useOpenTab } from '#src/layout/openTab.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { ImageViewer, type MarkedPicture } from '#src/viewer/ImageViewer.tsx';

export function ScreenShotSend({ agent, name, frame }: { agent: string; name: string; frame: ScreenFrame | null }) {
  const [shot, setShot] = useState<string | null>(null);
  // eslint-disable-next-line no-restricted-syntax -- sending a marked picture brings the chat up; no link is clicked
  const openTab = useOpenTab();
  const send = (marked: MarkedPicture[], picked?: string) => {
    const to = picked ?? agent;
    openTab(chatOf(to), 'here');
    setTimeout(() => toChat(to, marked));
  };
  return (
    <>
      <IconButton
        label={`Screenshot to send to ${name}`}
        disabled={!frame}
        onClick={() => frame && setShot(`data:image/jpeg;base64,${frame.data}`)}
      >
        <Camera size={14} />
      </IconButton>
      {shot && (
        <ImageViewer
          pictures={[{ url: shot, name: 'screen.jpg' }]}
          onClose={() => setShot(null)}
          doneLabel="Send to chat"
          sendTo={agent}
          sendBare
          pen
          onMarked={send}
        />
      )}
    </>
  );
}
