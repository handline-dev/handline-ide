// The answer to a prompt the agent is stuck on, for the PC card and the phone's: what is picked or typed, the clicked option, the
// decided write and its pending mark.
import { useEffect, useState } from 'react';
import { promptChoices, splitCancel } from '@handline/app-core/shared';
import { useSelector } from '@handline/app-react';
import type { Prompt } from '@handline/client';
import { usePending, useWrite } from '#src/write.ts';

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
  return {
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
