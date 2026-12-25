// Lists of write methods kept beside the writes table, each for its own reason.

/** What a structured agent has no terminal for: a write of these to one is a bug in the view, not a refusal to wait for. */
export const NOT_FOR_STRUCTURED = ['input.take', 'input.release'] as const;

/** What goes at once, outside its agent's queue of writes: a Stop does not wait for the wake or message still out. */
export const AT_ONCE: ReadonlySet<string> = new Set(['session.interrupt']);

/** Pairing calls before hello, plus the paired device's push token from the OS. */
export const PAIRING = [
  'device.redeem',
  'device.redeem_failed',
  'person.join',
  'device.ask',
  'device.ask_reveal',
  'device.push_token',
] as const;

/** Agent commands: an agent sends these, the UI never does. Guard test 2 reads this list. */
export const NOT_FROM_UI = [
  'say',
  'hook.record',
  'subagent.start', // the PreToolUse hook asks before an Agent call
  'task.wait', // hl task wait; no screen opens a gate yet
  'proposal.propose',
  'task.begin',
  'task.start',
  'task.progress',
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
  'webtab.view',
  'webtab.frame',
  'webtab.passkey',
  'webtab.held',
  'webtab.continue',
  'webtab.here',
  'webtab.open',
  'webtab.use',
  'webtab.release',
  'webtab.close',
  // The app's connection tells the office it shows as the person moves; no press of theirs is a write.
  'presence.office',
  // A runner's own: it asks its master for the relay link it falls back on.
  'device.relay',
] as const;
