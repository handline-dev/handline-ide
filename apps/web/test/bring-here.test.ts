import { describe, expect, it } from 'vitest';
import { canBringHere } from '#src/tools/bringHere.ts';

const base = { holdsPages: true, onMaster: true, held: false, url: 'https://example.com/' };

describe('Open here on an agent’s page shown as pictures', () => {
  it('shows in the desktop app for a page that runs elsewhere', () => {
    expect(canBringHere(base)).toBe(true);
  });
  it('does not show on the phone or in a plain browser, for an agent on a joined Mac, a page here already, or one with no address', () => {
    expect(canBringHere({ ...base, holdsPages: false })).toBe(false);
    expect(canBringHere({ ...base, onMaster: false })).toBe(false);
    expect(canBringHere({ ...base, held: true })).toBe(false);
    expect(canBringHere({ ...base, url: undefined })).toBe(false);
  });
});
