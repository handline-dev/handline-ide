import { describe, expect, it } from 'vitest';
import { middle } from '#src/tools/webDownload.tsx';

describe('a downloaded file name in the toast', () => {
  it('keeps a short name and cuts a long one in its middle, its end and extension kept', () => {
    expect(middle('a.pdf')).toBe('a.pdf');
    const cut = middle('developerID_application_for_the_company (1).cer', 30);
    expect(cut).toHaveLength(30);
    expect(cut.endsWith('(1).cer')).toBe(true);
    expect(cut.startsWith('developerID')).toBe(true);
  });
});
