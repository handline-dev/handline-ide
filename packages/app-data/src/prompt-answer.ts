// The answer to a prompt the agent is stuck on, for the PC card and the phone's: what is picked or typed, the clicked option, the
// decided write and its pending mark.
import { useEffect, useState } from 'react';
import { promptChoices, splitCancel } from '@handline/app-core/shared';
import { useSelector } from '@handline/app-react';
import type { Prompt, PromptOption } from '@handline/client';
import { useNameOf } from '#src/read.ts';
import { usePending, useWrite } from '#src/write.ts';

/** A rule as the founder reads it: Claude Code's Bash(npm test) is the command, npm test. */
export const ruleText = (rule: string) => /^Bash\((?<cmd>.*)\)$/s.exec(rule)?.groups?.cmd ?? rule;

export function usePromptAnswer(agent: string, p: Prompt) {
  const answer = useWrite('prompt.answer', agent);
  const sent = usePending('prompt.answer').find((v) => v.agent === agent && v.prompt === p.id);
  const rules = useSelector((s) => s.can('answer.add'));
  const [picked, setPicked] = useState<string[]>([]);
  const [typing, setTyping] = useState(false);
  const [text, setText] = useState('');
  useEffect(() => {
    // a new prompt starts clean
    setPicked([]);
    setTyping(false);
    setText('');
  }, [p.id]);

  const all = promptChoices(p, { rules });
  const { cancel, opts } = splitCancel(p, all);
  const send = (choice: string | string[] | { text: string }) => answer.mutate({ agent, prompt: p.id, choice });
  const toggle = (key: string) => setPicked((l) => (l.includes(key) ? l.filter((k) => k !== key) : [...l, key]));
  const nameOf = useNameOf();
  /** What an option says: for a permission the terminal's own answers, Yes, Yes and not again for what the rule names, No. */
  const label = (o: PromptOption): string => {
    if (p.kind !== 'permission') return o.label;
    if (o.rule) return `Yes, and don't ask ${nameOf(agent)} again for ${ruleText(o.rule)}`; // copy-ok: Claude Code's own prompt words
    if (o.answer === 'yes') return 'Yes';
    return o.answer === 'no' ? 'No' : o.label;
  };
  return {
    label,
    /** The answer on its way: an option's key, the keys of several, or {text}; undefined for none. */
    sending: sent?.choice,
    picked,
    typing,
    setTyping,
    text,
    setText,
    all,
    cancel,
    opts,
    multi: p.multi === true,
    question: p.kind === 'question',
    send,
    toggle,
  };
}
