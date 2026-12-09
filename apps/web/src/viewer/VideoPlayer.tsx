// A video a comment carries, played in a window: from its thumbnail in the chat or on a sub-task's Result tab.
import { useAttachmentUrl } from '@handline/app-data';
import { useState } from 'react';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';

export function playVideo(id: string, name: string) {
  void openModal<void>((close) => (
    <ModalFrame title={name} size="xl" onClose={() => close()}>
      <Player id={id} />
    </ModalFrame>
  ));
}

function Player({ id }: { id: string }) {
  const [attempt, setAttempt] = useState(0);
  const { url, failed } = useAttachmentUrl(id, { thumb: false, attempt });
  if (failed) return <LoadFailed what="Video" className="pb-4" retry={() => setAttempt((n) => n + 1)} />;
  return url ? (
    <video src={url} controls autoPlay className="mb-4 w-full rounded-md bg-fg" />
  ) : (
    <div className="mb-4 aspect-video rounded-md bg-hover/30" />
  );
}
