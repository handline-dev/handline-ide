// Answered app-capture asks in an agent's chat: always allowed, allowed once on another device, denied.
import type { FakeDaemon } from '#src/daemon.ts';

export function answeredCaptures(d: FakeDaemon, { agent, at }: { agent: string; at: string }) {
  const answers: { label: string; by: string }[] = [
    { label: 'Allowed always', by: '' },
    { label: 'Allowed', by: 'iPhone' },
    { label: 'Denied', by: '' },
  ];
  answers.forEach(({ label, by }, n) => {
    const when = new Date(Date.parse(at) + n * 60_000).toISOString();
    d.chat.seedItem(agent, {
      at: when,
      kind: 'prompt',
      open: false,
      prompt: {
        id: `capture-${n}`,
        agent,
        kind: 'permission',
        tool: 'Screen capture',
        command: 'Capture Safari',
        lines: [],
        options: [],
        since: when,
        source: 'capture',
        app: { bundle: 'com.apple.Safari', name: 'Safari' },
      },
      answer: { label, by, at: when },
    });
  });
}
