import { test } from 'node:test';
import assert from 'node:assert/strict';
import { imageSize } from '#src/image-size.ts';

const bytes = (...parts: (string | number[])[]) =>
  Buffer.concat(parts.map((p) => (typeof p === 'string' ? Buffer.from(p, 'latin1') : Buffer.from(p))));
// A JPEG's frame header for 640 by 480, and an Exif segment that says orientation o.
const frame = [0xff, 0xc0, 0, 11, 8, 1, 0xe0, 2, 0x80, 1, 1, 0x11, 0];
const exif = (o: number) =>
  bytes([0xff, 0xe1, 0, 34], 'Exif\0\0', 'MM', [0, 42, 0, 0, 0, 8, 0, 1, 1, 0x12, 0, 3, 0, 0, 0, 1, 0, o, 0, 0, 0, 0, 0, 0]);

test("a picture's size is read from its header, as drawn", () => {
  const jpeg = (o: number) => Buffer.concat([bytes([0xff, 0xd8]), exif(o), bytes(frame)]);
  assert.deepEqual(imageSize('image/jpeg', jpeg(1)), { width: 640, height: 480 });
  assert.deepEqual(imageSize('image/jpeg', jpeg(6)), { width: 480, height: 640 });
  assert.deepEqual(imageSize('image/jpeg', bytes([0xff, 0xd8, 0xff], frame)), { width: 640, height: 480 });
  assert.deepEqual(imageSize('image/gif', bytes('GIF89a', [3, 0, 2, 0])), { width: 3, height: 2 });
  const webp = bytes('RIFF', [0, 0, 0, 0], 'WEBPVP8X', [10, 0, 0, 0, 0, 0, 0, 0, 3, 0, 0, 2, 0, 0]);
  assert.deepEqual(imageSize('image/webp', webp), { width: 4, height: 3 });
  assert.deepEqual(imageSize('image/png', Buffer.from('not a picture')), {});
  assert.deepEqual(imageSize('text/markdown', bytes('GIF89a', [3, 0, 2, 0])), {});
});
