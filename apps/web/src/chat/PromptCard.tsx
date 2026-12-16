import { CommandText } from '#src/ui/CommandText.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { toolVerb } from '@handline/app-core/chat';
import { checkedKeys } from '@handline/app-core/shared';
import { useAgentDetail, useNameOf, usePromptAnswer } from '@handline/app-data';
import { ruleText } from '#src/settings/AllowRules.tsx';
import type { Prompt } from '@handline/client';
import { AnimatePresence, motion } from 'framer-motion';
import { Check, MessageCircleQuestion, SendHorizontal, ShieldAlert, SquareTerminal } from 'lucide-react';
import { withAgent } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { useState, type SubmitEvent } from 'react';
import { spring } from '#src/motion.ts';
import { Button } from '#src/ui/Button.tsx';
import { Input } from '#src/ui/Field.tsx';
import { Refs } from '#src/ui/refs.tsx';
import { PermissionChoices } from '#src/chat/PermissionChoices.tsx';

/** At the end of a chat whose agent waits on a prompt: answer it here, Allow or Deny, or a question's choices. */
/** `commandWhole`: the command shows whole, not cut to three lines (Requests' detail, which has the room). */
export function PromptCard({ agent, commandWhole = false }: { agent: string; commandWhole?: boolean }) {
  const prompt = useAgentDetail(agent).data?.prompt;
  // Answered, the card folds away by its height rather than vanishing.
  return (
    <AnimatePresence initial={false}>
      {prompt && (
        <motion.div
          key={prompt.id}
          initial={{ height: 0, opacity: 0 }}
          animate={{ height: 'auto', opacity: 1 }}
          exit={{ height: 0, opacity: 0 }}
          transition={spring}
          className="overflow-hidden"
        >
          <Card agent={agent} p={prompt} commandWhole={commandWhole} />
        </motion.div>
      )}
    </AnimatePresence>
  );
}

/** A prompt only its terminal can answer: Open terminal, and the panel's lines the card does not already show. */
function NoChoices({ agent, p, title }: { agent: string; p: Prompt; title: string }) {
  const hasTerminal = !!useAgentDetail(agent).data?.terminal;
  const open = useOpenable(withAgent('shell', agent));
  const said = new Set([title, p.reason ?? ''].map((l) => l.trim()));
  const rest = p.command ? [] : p.lines.filter((l) => l.trim() && !said.has(l.trim()));
  if (!hasTerminal && !rest.length) return null;
  return (
    <div className="flex flex-col items-start gap-2 pl-6">
      {rest.length > 0 && (
        <div className="w-full">
          <CommandText text={rest.join('\n')} />
        </div>
      )}
      {hasTerminal && (
        <Button icon={<SquareTerminal />} {...open}>
          Open terminal
        </Button>
      )}
    </div>
  );
}

/** A question's own words: its panel's lines that are not one of its choices. */
export const questionText = (p: Prompt) => {
  const labels = new Set(p.options.map((o) => o.label.trim()));
  return p.lines.map((l) => l.trim()).find((l) => l && !labels.has(l) && !/^\d+\.\s/.test(l)) ?? null;
};

function Card({ agent, p, commandWhole }: { agent: string; p: Prompt; commandWhole: boolean }) {
  const a = usePromptAnswer(agent, p);
  const permission = p.kind === 'permission';
  let title: string;
  if (permission) {
    const verb = toolVerb(p.tool);
    title = verb.charAt(0).toUpperCase() + verb.slice(1);
  } else if (a.question) title = questionText(p) ?? 'Question';
  else title = 'The agent asks';
  const nameOf = useNameOf();
  const [whole, setWhole] = useState(commandWhole);
  const keep = useKeepPlace(whole);
  const long = !!p.command && (p.command.split('\n').length > 3 || p.command.length > 240);
  const { send, sending } = a;
  const busy = (key: string) => sending === key;
  const locked = sending !== undefined;
  // The terminal's own answers: Yes, Yes and not again for what the rule names, No.
  const label = (o: (typeof a.opts)[number]) => {
    if (!permission) return o.label;
    if (o.rule) return `Yes, and don't ask ${nameOf(agent)} again for ${ruleText(o.rule)}`; // copy-ok: Claude Code's own prompt words
    if (o.answer === 'yes') return 'Yes';
    if (o.answer === 'no') return 'No';
    return o.label;
  };
  const shown =
    a.opts.length === 0 ? (
      <NoChoices agent={agent} p={p} title={title} />
    ) : a.multi ? (
      <div className="flex flex-col gap-1.5 pl-6">
        {a.opts.map((o) => (
          <label key={o.key} className="flex items-center gap-2">
            <input type="checkbox" checked={a.picked.includes(o.key)} onChange={() => a.toggle(o.key)} />
            {o.label}
          </label>
        ))}
        <div className="flex gap-2 pt-1">
          <Button
            variant="primary"
            icon={<Check />}
            disabled={!a.picked.length || locked}
            busy={Array.isArray(sending)}
            onClick={() => send(checkedKeys(a.opts, a.picked))}
          >
            Submit
          </Button>
          {a.cancel && (
            <Button disabled={locked} busy={busy(a.cancel.key)} onClick={() => send(a.cancel!.key)}>
              Cancel
            </Button>
          )}
        </div>
      </div>
    ) : permission ? (
      <PermissionChoices choices={a.opts.map((o) => ({ key: o.key, label: label(o) }))} busy={busy} locked={locked} pick={send} />
    ) : (
      <div className="flex flex-wrap gap-2 pl-6">
        {a.opts.map((o) => (
          <Button
            key={o.key}
            {...((o.answer === 'yes' && !o.rule) || (!permission && o.highlighted)
              ? { variant: 'primary' as const, icon: <Check /> }
              : { variant: 'secondary' as const })}
            busy={busy(o.key)}
            disabled={locked}
            onClick={() => send(o.key)}
          >
            {label(o)}
          </Button>
        ))}
        {a.question && !a.typing && (
          <Button variant="ghost" onClick={() => a.setTyping(true)}>
            Other…
          </Button>
        )}
        {a.cancel && (
          <Button variant="ghost" disabled={locked} busy={busy(a.cancel.key)} onClick={() => send(a.cancel!.key)}>
            Cancel
          </Button>
        )}
      </div>
    );
  const submitText = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (a.text.trim()) send({ text: a.text.trim() });
  };
  return (
    <div className="mt-2 flex flex-col gap-3 rounded-lg border border-border p-3 text-sm">
      <div className="flex gap-2.5">
        {permission ? (
          <ShieldAlert size={16} className="mt-0.5 shrink-0 text-warning" />
        ) : (
          <MessageCircleQuestion size={16} className="mt-0.5 shrink-0 text-warning" />
        )}
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <p className="text-fg">{title}</p>
          {p.reason && (
            <p className="text-muted">
              <Refs text={p.reason} />
            </p>
          )}
          {p.command && (
            <div className="mt-1 flex flex-col items-start gap-1">
              {/* Up to three lines; Show all opens it whole. */}
              <pre
                className={`w-full rounded-md border border-border bg-surface px-2.5 py-2 font-mono text-xs break-all whitespace-pre-wrap text-fg ${whole ? '' : 'line-clamp-3'}`}
              >
                {p.command}
              </pre>
              {long && (
                <button
                  type="button"
                  {...keep}
                  aria-expanded={whole}
                  onClick={() => setWhole(!whole)}
                  className="text-xs text-accent hover:underline"
                >
                  {whole ? 'Show less' : 'Show all'}
                </button>
              )}
            </div>
          )}
        </div>
      </div>
      {shown}
      {a.typing && (
        <form className="flex gap-2 pl-6" onSubmit={submitText}>
          <Input autoFocus value={a.text} onChange={(e) => a.setText(e.target.value)} placeholder="Your answer" />
          <Button
            type="submit"
            variant="primary"
            icon={<SendHorizontal />}
            disabled={!a.text.trim() || locked}
            busy={typeof sending === 'object' && !Array.isArray(sending)}
          >
            Send
          </Button>
        </form>
      )}
    </div>
  );
}
