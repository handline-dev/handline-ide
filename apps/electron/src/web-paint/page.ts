// In the app window's preload: each frame of a web tab's offscreen page (tabs.ts) is drawn on each of the window's
// <canvas data-web-paint="<tab>"> (a pane kept under another shows the page too when it comes back), at the frame's own pixels; a
// frame for a tab with no canvas is let go.

/** The part of a received shared texture this uses. */
export interface Received {
  getVideoFrame(): VideoFrame;
  release(): void;
}

/** The part of Electron's renderer sharedTexture this uses. */
export interface Receiver {
  setSharedTextureReceiver(f: (data: { importedSharedTexture: Received }, ...args: unknown[]) => Promise<void>): void;
}

/** The part of a canvas this draws on. */
export interface Canvas {
  width: number;
  height: number;
  getContext(kind: '2d'): { drawImage(image: VideoFrame, x: number, y: number): void } | null;
}

export function drawFrames(receiver: Receiver, find: (tab: string) => Canvas[]): void {
  receiver.setSharedTextureReceiver(async ({ importedSharedTexture: texture }, tab) => {
    try {
      const canvases = typeof tab === 'string' ? find(tab) : [];
      if (canvases.length) draw(canvases, texture);
    } finally {
      texture.release();
    }
  });
}

function draw(canvases: Canvas[], texture: Received): void {
  const frame = texture.getVideoFrame();
  try {
    const { displayWidth: width, displayHeight: height } = frame;
    for (const canvas of canvases) {
      if (canvas.width !== width) canvas.width = width;
      if (canvas.height !== height) canvas.height = height;
      canvas.getContext('2d')?.drawImage(frame, 0, 0);
    }
  } finally {
    frame.close();
  }
}

/** The window's canvases for a tab. */
export function canvasesOf(doc: Document, tab: string): HTMLCanvasElement[] {
  const found = doc.querySelectorAll(`canvas[data-web-paint="${CSS.escape(tab)}"]`);
  return Array.from(found).filter((el): el is HTMLCanvasElement => el instanceof HTMLCanvasElement);
}
