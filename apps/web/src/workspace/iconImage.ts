// An uploaded workspace icon: the picture's centre square, shrunk to a small png the daemon keeps as a data URL.

export const ICON_PX = 64;
/** The daemon's limit on a kept image, in bytes. */
export const ICON_MAX = 32 << 10;

export const isImageIcon = (icon: string | undefined) => !!icon?.startsWith('data:image/');

/** The largest centred square of a w × h picture. */
export function centreSquare(w: number, h: number) {
  const side = Math.min(w, h);
  return { x: Math.floor((w - side) / 2), y: Math.floor((h - side) / 2), side };
}

/** The file as a 64 px png data URL; rejects a file that is not a picture or comes out too big. */
export async function iconFromFile(file: File): Promise<string> {
  if (!file.type.startsWith('image/')) throw new Error('Not an image');
  const bitmap = await createImageBitmap(file);
  const { x, y, side } = centreSquare(bitmap.width, bitmap.height);
  const canvas = document.createElement('canvas');
  canvas.width = ICON_PX;
  canvas.height = ICON_PX;
  const ctx = canvas.getContext('2d');
  if (!ctx) throw new Error('Cannot draw the image');
  ctx.imageSmoothingQuality = 'high';
  ctx.drawImage(bitmap, x, y, side, side, 0, 0, ICON_PX, ICON_PX);
  bitmap.close();
  const url = canvas.toDataURL('image/png');
  if (url.length > ICON_MAX) throw new Error('Image is too detailed');
  return url;
}
