import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { expect, it, vi } from 'vitest';
import { MessageImages } from '#src/chat/MessageImages.tsx';

const played = vi.hoisted(() => vi.fn());
vi.mock('#src/viewer/VideoPlayer.tsx', () => ({ playVideo: played }));
vi.mock('@handline/app-data', () => ({
  useReadAttachment: () => vi.fn(),
  useAttachmentUrl: () => ({}),
  useFolderFiles: () => undefined,
  folderFileId: () => '',
}));
vi.mock('#src/layout/openable.tsx', () => ({ useOpenable: () => ({}) }));

it('a video attached as a plain file plays when its chip is clicked', async () => {
  (globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;
  const host = document.createElement('div');
  const root = createRoot(host);
  await act(async () => root.render(<MessageImages images={[{ id: 'f1', name: 'run.mp4', mime: 'video/mp4', size: 330_000 }]} />));
  const chip = host.querySelector('button')!;
  expect(chip.title).toBe('Play run.mp4');
  await act(async () => chip.click());
  expect(played).toHaveBeenCalledWith('f1', 'run.mp4');
  await act(async () => root.unmount());
});
