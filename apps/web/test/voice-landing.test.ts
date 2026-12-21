import { describe, expect, it } from 'vitest';
import { landing } from '#src/chat/voice/landing.ts';

describe('landing', () => {
  it('puts the words at the caret, replaces them as they grow, and takes them out on a cancel', () => {
    const land = landing();
    const first = land('chat', 'Fix the today', 7);
    expect(first).toEqual({ text: 'Fix the chat today', caret: 12 });
    const second = land('chat box', first.text, first.caret);
    expect(second).toEqual({ text: 'Fix the chat box today', caret: 16 });
    expect(land('', second.text, second.caret)).toEqual({ text: 'Fix the today', caret: 7 });
  });

  it('lands at the caret as it is when the words come, after what was typed meanwhile', () => {
    expect(landing()('open it', 'Then ', 5)).toEqual({ text: 'Then open it', caret: 12 });
  });

  it('replaces placed words where they stand after an edit around them, and keeps the caret of that edit', () => {
    const after = landing();
    after('it', 'is it here? ', 12);
    expect(after('it works', 'is it here? it!', 15)).toEqual({ text: 'is it here? it works!', caret: 21 });
    const before = landing();
    before('it', 'it ', 3);
    expect(before('it works', 'so it it', 3)).toEqual({ text: 'so it it works', caret: 3 });
  });

  it('leaves a box whose placed words the person changed', () => {
    const land = landing();
    land('open', '', 0);
    expect(land('open it all', 'Nothing', 2)).toEqual({ text: 'Nothing', caret: 2 });
  });
});
