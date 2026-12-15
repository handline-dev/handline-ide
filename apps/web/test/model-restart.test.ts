import { expect, it } from 'vitest';
import { asksFirst, restartWords } from '#src/chat/agent/ModelChip.tsx';

it('an effort change says it hands off and starts a new conversation on the new effort', () => {
  const w = restartWords({ effort: 'max' });
  expect(w.title).toBe('Change effort to max?');
  expect(w.message).toBe('New conversation on max effort when idle');
  expect(w.confirm).toBe('Change');
});

it('a model change names the model, or the tool when the model moves the agent to another', () => {
  expect(restartWords({ model: 'sonnet 5.5' }).title).toBe('Switch to sonnet 5.5?');
  const w = restartWords({ model: 'gpt-6-luna', tool: 'Codex' });
  expect(w.title).toBe('Switch to Codex?');
  expect(w.message).toBe('New conversation on gpt-6-luna when idle');
  expect(w.confirm).toBe('Switch');
});

it('asks first only for an open session that has had a prompt', () => {
  expect(asksFirst({ session_open: true })).toBe(true);
  expect(asksFirst({ session_open: true, session_unprompted: true })).toBe(false);
  expect(asksFirst({ session_open: false })).toBe(false);
});
