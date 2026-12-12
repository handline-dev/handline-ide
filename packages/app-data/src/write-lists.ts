// Lists of write methods kept beside the writes table, each for its own reason.

/** What a structured agent has no terminal for: a write of these to one is a bug in the view, not a refusal to wait for. */
export const NOT_FOR_STRUCTURED = ['session.input', 'session.keys', 'input.take', 'input.release'] as const;

/** What goes at once, outside its agent's queue of writes: a Stop does not wait for the wake or message still out. */
export const AT_ONCE: ReadonlySet<string> = new Set(['session.interrupt']);

/** The pairing writes run outside the cache: the redeem and an invited device's join before hello; the push token once paired, from the OS. */
export const PAIRING = ['device.redeem', 'person.join', 'device.push_token'] as const;

/** Agent commands: an agent sends these, the UI never does. Guard test 2 reads this list. */
export const NOT_FROM_UI = [
  'session.wake', // a message to a closed agent starts it; no screen wakes one by hand
  'say',
  'hook.record',
  'subagent.start', // the PreToolUse hook asks before an Agent call
  'task.wait', // hl task wait; no screen opens a gate yet
  'proposal.propose',
  'task.begin',
  'task.start',
  'task.progress',
  'task.reason', // hl task reason: the holder says why its task costs what it does
  'task.handoff',
  // `hl withdraw`: the app takes a message back through chat.cancel.
  'request.withdraw',
  // `hl lesson add` and `hl lesson merge`: an agent keeps its own lessons; the founder only removes one (lesson.remove).
  'lesson.add',
  'lesson.merge',
  // The desktop shell's own connection tells and serves its web tabs, and an agent's hl browser drives one; no screen does.
  'webtab.set',
  'webtab.drop',
  'webtab.serve',
  'webtab.frame',
  'webtab.passkey',
  'webtab.held',
  'webtab.continue',
  'webtab.here',
  'webtab.open',
  'webtab.use',
  'webtab.release',
  'webtab.close',
  // A runner's own: it asks its master for the relay link it falls back on.
  'device.relay',
] as const;
