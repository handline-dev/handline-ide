// Sample bytes and text the chat seeds use.
import { crc32, deflateSync } from 'node:zlib';

/** A one-colour PNG of the size given: a picture with a real height for a layout check. */
export function solidPng(w: number, h: number): Buffer {
  const chunk = (type: string, data: Buffer) => {
    const out = Buffer.concat([Buffer.alloc(4), Buffer.from(type), data, Buffer.alloc(4)]);
    out.writeUInt32BE(data.length, 0);
    const sum = crc32(out.subarray(4, out.length - 4));
    out.writeUInt32BE(sum, out.length - 4);
    return out;
  };
  const head = Buffer.alloc(13);
  head.writeUInt32BE(w, 0);
  head.writeUInt32BE(h, 4);
  head.set([8, 2, 0, 0, 0], 8);
  const row = Buffer.concat([Buffer.from([0]), Buffer.alloc(w * 3, 0x9a)]);
  const pixels = Buffer.concat(Array.from({ length: h }, () => row));
  return Buffer.concat([
    Buffer.from('89504e470d0a1a0a', 'hex'),
    chunk('IHDR', head),
    chunk('IDAT', deflateSync(pixels)),
    chunk('IEND', Buffer.alloc(0)),
  ]);
}

export const sampleHandoff = [
  '# handoff · architect',
  'request: T9201 from human - 태스크 화면에 코드 탭을 붙여줘', // local-ref-ok
  '',
  'State: branch t9201 @ 4c1e2a0, one commit on origin/main; tests green.', // local-ref-ok
  '- Code tab drawn from task.changes; All changes first.',
  "- Waiting on the founder's OK at #7720.",
  '',
  'next: on OK, hand t9201 to lander.', // local-ref-ok
  'Pitfalls: app-core tests are node:test (pnpm run test).',
  'Slowed: lint max-lines on rows.tsx cost 3 rounds.',
].join('\n');
