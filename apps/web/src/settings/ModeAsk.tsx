// The question before a change of this Mac's mode moves agents, at the control that opened it.
import type { modeAskOf } from '#src/settings/modeWords.ts';
import { ArrowRightLeft, Clock } from 'lucide-react';
import { confirmAt } from '#src/ui/confirmAt.tsx';

/** `run(atOnce)` makes the change; `atOnce` also stops the turns under way rather than waiting for their end. */
export function askModeMoves(anchor: HTMLElement, ask: NonNullable<ReturnType<typeof modeAskOf>>, run: (atOnce: boolean) => Promise<void>) {
  const turns = ask.turns > 0;
  void confirmAt(anchor, {
    title: ask.title,
    wide: true,
    message: (
      <ul className="list-disc pl-4">
        {ask.bullets.map((line) => (
          <li key={line}>{line}</li>
        ))}
      </ul>
    ),
    also: turns ? { text: 'Move now', icon: <ArrowRightLeft />, run: () => run(true) } : undefined,
    confirmText: turns ? 'As each turn ends' : 'Move',
    icon: turns ? <Clock /> : <ArrowRightLeft />,
    run: () => run(false),
  });
}
