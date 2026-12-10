import { describe, expect, it } from 'vitest';
import { answerText } from '#src/chat/AnsweredLine.tsx';

const at = '2026-12-10T00:00:00Z';

describe('answerText', () => {
  it('shows what was picked or typed for a question answered here', () => {
    expect(answerText({ label: 'Answered', note: 'Yes, Later', by: 'Sam', at })).toBe('You answered Yes, Later');
  });
  it('shows how a question closed with no answer here as itself', () => {
    expect(answerText({ label: 'Answered in the terminal', by: '', at })).toBe('Answered in the terminal');
    expect(answerText({ label: 'Withdrawn', by: '', at })).toBe('Withdrawn');
    expect(answerText({ label: 'Cancelled', by: 'Sam', at })).toBe('Cancelled');
  });
  it('reads a row closed before answers were recorded as answered in the terminal', () => {
    expect(answerText(undefined)).toBe('Answered in the terminal');
  });
});
