import { describe, expect, it } from 'vitest';
import { acceptFor, readSecretFile, sizeText } from '#src/ui/secretFile.ts';

describe('readSecretFile', () => {
  it('reads a text file and refuses empty, large and binary ones', async () => {
    const key = 'line one\nline two\n';
    expect(await readSecretFile(new Blob([key]))).toEqual({ value: key });
    expect(await readSecretFile(new Blob([]))).toEqual({ error: 'The file is empty' });
    expect(await readSecretFile(new Blob(['x'.repeat(64 * 1024 + 1)]))).toEqual({ error: 'Over 64 KB' });
    expect(await readSecretFile(new Blob([new Uint8Array([0x41, 0, 0x42])]))).toEqual({ error: 'Not a text file' });
    expect(await readSecretFile(new Blob([new Uint8Array([0xff, 0xfe, 0x41])]))).toEqual({ error: 'Not a text file' });
  });

  it('sizes and picker hints', () => {
    expect(sizeText(257)).toBe('257 B');
    expect(sizeText(1536)).toBe('1.5 KB');
    expect(acceptFor('ASC_KEY_P8')).toBe('.p8');
    expect(acceptFor('OPENAI_API_KEY')).toBeUndefined();
  });
});
