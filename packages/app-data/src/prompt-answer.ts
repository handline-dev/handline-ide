// The answer to a prompt the agent is stuck on, for the PC card and the phone's: what is picked or typed, the clicked option, the
// decided write and its pending mark.
import { useEffect, useState } from 'react';
import { promptChoices, splitCancel } from '@handline/app-core/shared';
import { useSelector } from '@handline/app-react';
import type { CallParams, Prompt, PromptOption } from '@handline/client';
import { useData } from '#src/data-context.ts';
import { port } from '#src/port.ts';
import { useNameOf } from '#src/read.ts';
import { noteSettled, settledOf, useSettled } from '#src/settled.ts';
import { useAnswered, usePending, useWrite } from '#src/write.ts';

/** A rule as the founder reads it: Claude Code's Bash(npm test) is the command, npm test. */
export const ruleText = (rule: string) => /^Bash\((?<cmd>.*)\)$/s.exec(rule)?.groups?.cmd ?? rule;

export type Choice = CallParams<'prompt.answer'>['choice'];

/** Ended, and not by an answer from this app: answered in the terminal or on another device, or withdrawn. */
export const NO_LONGER_WAITING = 'No longer waiting';

/** An answer in the words of how it ended, as the daemon keeps it: a permission Allowed, Allowed always or Denied, a question by what
 * was picked or typed. `yes`: whether it let the agent go on; null for a question, which has no yes or no. */
export function answerSaid(p: Prompt, choice: Choice): { yes: boolean | null; text: string } {
  if (typeof choice === 'object' && !Array.isArray(choice)) return { yes: null, text: `You answered ${choice.text}` };
  const keys = [choice].flat();
  const picked = p.options.filter((o) => keys.includes(o.key));
  if (p.kind === 'permission') {
    const yes = picked.some((o) => o.answer === 'yes');
    if (!yes) return { yes, text: 'Denied' };
    return { yes, text: picked.some((o) => o.rule || o.key === 'always') ? 'Allowed always' : 'Allowed' };
  }
  if (p.kind === 'question' && keys.includes('esc')) return { yes: false, text: 'Cancelled' };
  return { yes: null, text: `You answered ${picked.map((o) => o.label).join(', ')}` };
}

/** What this app answered prompt `id` of `agent` with, on its way or taken; undefined for none. */
export function usePromptAnswered(agent: string, id: string): Choice | undefined {
  const sent = usePending('prompt.answer');
  const taken = useAnswered('prompt.answer').map((x) => x.asked);
  return [...taken, ...sent].find((v) => v.agent === agent && v.prompt === id)?.choice;
}

const settledKey = (daemon: string, agent: string, id: string) => `${daemon}:prompt:${agent}:${id}`;

/** What the daemon said of an answer from this app that came after the prompt had ended, or undefined. */
export function usePromptSettled(agent: string, id: string) {
  const { daemon } = useData();
  return useSettled(settledKey(daemon, agent, id));
}

/** `told`: the card says a settled answer itself, in one brief toast (the chat's; the Requests view says it in its own line). */
export function usePromptAnswer(agent: string, p: Prompt, { told = false }: { told?: boolean } = {}) {
  const { daemon } = useData();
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
  const send = (choice: string | string[] | { text: string }) => {
    const sent = answer.mutateAsync(
      { agent, prompt: p.id, choice },
      {
        onError: (e) => {
          const settled = settledOf(e);
          if (settled) noteSettled(settledKey(daemon, agent, p.id), settled);
        },
      },
    );
    sent.catch((e: unknown) => {
      const settled = settledOf(e);
      if (told && settled) port().tellSettled?.(settled);
    });
  };
  const toggle = (key: string) => setPicked((l) => (l.includes(key) ? l.filter((k) => k !== key) : [...l, key]));
  const nameOf = useNameOf();
  /** What an option says: for a permission the terminal's own answers, Yes, Yes and not again for what the rule names, No. */
  const label = (o: PromptOption): string => {
    if (p.kind !== 'permission' || p.source === 'capture') return o.label;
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
