import { describe, expect, it } from 'vitest';
import { loopbackFrom } from '#src/ui/Markdown.tsx';

describe('loopbackFrom', () => {
  it('names the writing agent for a loopback page only', () => {
    expect(loopbackFrom('web:http://127.0.0.1:61803/a', { author: 'a1', isAgent: true })).toBe('a1');
    expect(loopbackFrom('web:https://example.com', { author: 'a1', isAgent: true })).toBeUndefined();
    expect(loopbackFrom('web:http://127.0.0.1:61803/a', { author: 'p1', isAgent: false })).toBeUndefined();
    expect(loopbackFrom('web:http://127.0.0.1:61803/a', { author: undefined, isAgent: true })).toBeUndefined();
  });
});
