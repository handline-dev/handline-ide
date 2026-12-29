// A picture's width and height as it is drawn, from its header, as the daemon reads them (attachments/dimensions.go).
import type { Attachment } from '@handline/contract';

type Size = Pick<Attachment, 'width' | 'height'>;

const IMAGES = new Set(['image/png', 'image/jpeg', 'image/gif', 'image/webp']);

/** The size of an image file; nothing for another type, or a header that cannot be read. */
export function imageSize(mime: string, data: Buffer): Size {
  if (!IMAGES.has(mime)) return {};
  const [width, height] = (mime === 'image/webp' ? webp(data) : (png(data) ?? gif(data) ?? jpeg(data))) ?? [0, 0];
  return width > 0 && height > 0 ? { width, height } : {};
}

type Pair = [number, number] | undefined;

const has = (b: Buffer, at: number, text: string) => b.toString('latin1', at, at + text.length) === text;

const png = (b: Buffer): Pair =>
  b.length >= 24 && has(b, 0, '\x89PNG\r\n\x1a\n') && has(b, 12, 'IHDR') ? [b.readUInt32BE(16), b.readUInt32BE(20)] : undefined;

const gif = (b: Buffer): Pair =>
  b.length >= 10 && (has(b, 0, 'GIF87a') || has(b, 0, 'GIF89a')) ? [b.readUInt16LE(6), b.readUInt16LE(8)] : undefined;

/** The first frame header's size, its sides swapped when the Exif orientation before it turns the picture a quarter round (5 to 8). */
function jpeg(b: Buffer): Pair {
  if (b.length < 4 || b.readUInt16BE(0) !== 0xffd8) return undefined;
  let turned = false;
  for (let i = 2; i + 4 <= b.length && b[i] === 0xff;) {
    const marker = b[i + 1];
    if (marker === 0xff) {
      i++; // a fill byte before the marker
      continue;
    }
    const n = b.readUInt16BE(i + 2);
    // SOF0 to SOF2, the frames the daemon's decoder reads.
    if (marker >= 0xc0 && marker <= 0xc2) {
      if (i + 9 > b.length) return undefined;
      const [height, width] = [b.readUInt16BE(i + 5), b.readUInt16BE(i + 7)];
      return turned ? [height, width] : [width, height];
    }
    if (marker === 0xda || n < 2) return undefined;
    const seg = b.subarray(i + 4, i + 2 + n);
    if (marker === 0xe1 && has(seg, 0, 'Exif\0\0')) turned = orientation(seg.subarray(6)) >= 5;
    i += 2 + n;
  }
  return undefined;
}

/** The Orientation tag (0x0112) of a TIFF block's first IFD; 1 when there is none it knows. */
function orientation(t: Buffer): number {
  const order = t.toString('latin1', 0, 2);
  if (t.length < 8 || (order !== 'II' && order !== 'MM')) return 1;
  const u16 = (at: number) => (order === 'II' ? t.readUInt16LE(at) : t.readUInt16BE(at));
  const ifd = order === 'II' ? t.readUInt32LE(4) : t.readUInt32BE(4);
  if (ifd < 8 || ifd + 2 > t.length) return 1;
  for (let k = 0, e = ifd + 2; k < u16(ifd) && e + 12 <= t.length; k++, e += 12) {
    if (u16(e) === 0x0112) return u16(e + 8) <= 8 ? u16(e + 8) : 1;
  }
  return 1;
}

/** A WebP file's lossy (VP8), lossless (VP8L) or extended (VP8X) header. */
function webp(b: Buffer): Pair {
  if (b.length < 30 || !has(b, 0, 'RIFF') || !has(b, 8, 'WEBP')) return undefined;
  if (has(b, 12, 'VP8 ') && has(b, 23, '\x9d\x01\x2a')) return [b.readUInt16LE(26) & 0x3fff, b.readUInt16LE(28) & 0x3fff];
  if (has(b, 12, 'VP8L') && b[20] === 0x2f) {
    const bits = b.readUInt32LE(21);
    return [(bits & 0x3fff) + 1, ((bits >>> 14) & 0x3fff) + 1];
  }
  if (has(b, 12, 'VP8X')) return [b.readUIntLE(24, 3) + 1, b.readUIntLE(27, 3) + 1];
  return undefined;
}
