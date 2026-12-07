import { describe, expect, it } from 'vitest';
import { withQuote } from '#src/tools/taskQuote.tsx';

describe('withQuote', () => {
  it('quotes each line into an empty draft, a blank line after', () => {
    expect(withQuote('', 'one\ntwo')).toBe('> one\n> two\n\n');
  });
  it('puts a blank line between the draft and the quote', () => {
    expect(withQuote('> a\n\nmy remark  \n', 'b')).toBe('> a\n\nmy remark\n\n> b\n\n');
  });
  it('keeps a blank line inside the passage as a bare quote mark', () => {
    expect(withQuote('', 'a\n\nb')).toBe('> a\n>\n> b\n\n');
  });
});
