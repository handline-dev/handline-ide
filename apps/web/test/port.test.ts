import { afterEach, describe, expect, it, vi } from 'vitest';
import { webPort } from '#src/port.ts';

afterEach(() => vi.restoreAllMocks());

describe('what the page gives the data layer', () => {
  it('runs what must not be lost on either way a page goes, until told to stop', () => {
    const run = vi.fn();
    const off = webPort.onLeave(run);
    window.dispatchEvent(new Event('beforeunload'));
    window.dispatchEvent(new Event('pagehide'));
    expect(run).toHaveBeenCalledTimes(2);
    off();
    window.dispatchEvent(new Event('beforeunload'));
    window.dispatchEvent(new Event('pagehide'));
    expect(run).toHaveBeenCalledTimes(2);
  });

  it('lets go of the very address it made for a picture', () => {
    URL.createObjectURL = vi.fn(() => 'blob:one');
    URL.revokeObjectURL = vi.fn();
    const p = webPort.picture({ mime: 'image/png', parts: [new Uint8Array([1])] });
    expect(p.url).toBe('blob:one');
    p.free();
    expect(URL.revokeObjectURL).toHaveBeenCalledExactlyOnceWith('blob:one');
  });
});
