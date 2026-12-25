import { CommandText } from '#src/ui/CommandText.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { checkedKeys, promptHead } from '@handline/app-core/shared';
import { useAgentDetail, useAgents, usePromptAnswer } from '@handline/app-data';
import type { Prompt } from '@handline/client';
import { AnimatePresence, motion } from 'framer-motion';
import { Check, MessageCircleQuestion, ShieldAlert, SquareTerminal, TriangleAlert } from 'lucide-react';
import { useLost } from '#src/connection/lost.ts';
import { withAgent } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { useState, type ReactNode } from 'react';
import { spring } from '#src/motion.ts';
import { Button } from '#src/ui/Button.tsx';
import { Unfold } from '#src/ui/Grow.tsx';
import { Refs } from '#src/ui/refs.tsx';
import { PermissionChoices } from '#src/chat/PermissionChoices.tsx';
import { CARD_BLOCK } from '#src/chat/cardBlock.ts';
import { AppIcon } from '#src/ui/AppIcon.tsx';
import { openGrantWindow, useMacGrants } from '#src/settings/data/macGrants.ts';

/** At the end of a chat whose agent waits on a prompt: answer it here, Allow or Deny, or a question's choices. */
export function PromptCard({ agent }: { agent: string }) {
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
          <PromptBox agent={agent} p={prompt} />
        </motion.div>
      )}
    </AnimatePresence>
  );
}

/** A prompt only its terminal can answer: Open terminal, and the panel's lines the card does not already show. */
function NoChoices({ agent, p, title }: { agent: string; p: Prompt; title: string }) {
  const chatOnly = !!useAgents().data?.agents.find((a) => a.key === agent)?.chat_only;
  const hasTerminal = !!useAgentDetail(agent).data?.terminal && !chatOnly;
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

/** One prompt and its answers. `commandWhole`: the command shows whole, not cut to three lines (Requests' detail, which has the room).
 * `ended`: how it ended, in place of its answers once it waits no more. `footer`: a row under it all, after a line. */
export function PromptBox({
  agent,
  p,
  commandWhole = false,
  titled = true,
  ended,
  footer,
}: {
  agent: string;
  p: Prompt;
  commandWhole?: boolean;
  /** False where a header above already says the title (Requests' detail). */
  titled?: boolean;
  ended?: ReactNode;
  footer?: ReactNode;
}) {
  const a = usePromptAnswer(agent, p, { told: titled });
  const permission = p.kind === 'permission';
  const head = promptHead(p);
  const title = permission || a.question ? head.title : 'The agent asks';
  // A capture's command is its title, "Capture Safari", which the title says with the app's icon; its reason goes under it.
  const capture = p.source === 'capture' && !!p.app;
  const control = capture && p.grant === 'control';
  const grants = useMacGrants();
  const needsAccessibility = control && !ended && grants.asked.includes('accessibility') && !grants.on.accessibility;
  // A permission's reason is its title; what it wants to do goes under it.
  const under = permission && p.reason && !capture ? head.verb : null;
  const [whole, setWhole] = useState(commandWhole);
  const keep = useKeepPlace(whole);
  const long = !!p.command && (p.command.split('\n').length > 3 || p.command.length > 240);
  const { send, sending } = a;
  const busy = (key: string) => sending === key;
  const locked = useLost() || sending !== undefined;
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
      <PermissionChoices choices={a.opts.map((o) => ({ key: o.key, label: a.label(o) }))} busy={busy} locked={locked} pick={send} />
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
            {a.label(o)}
          </Button>
        ))}
        {a.cancel && (
          <Button variant="ghost" disabled={locked} busy={busy(a.cancel.key)} onClick={() => send(a.cancel!.key)}>
            Cancel
          </Button>
        )}
      </div>
    );
  const iconLook = `mt-0.5 shrink-0 ${ended ? 'text-muted' : 'text-warning-text'}`;
  return (
    <div className={`${CARD_BLOCK} flex flex-col rounded-lg border border-border p-3 text-sm`}>
      <div className="flex gap-2.5">
        {permission ? <ShieldAlert size={16} className={iconLook} /> : <MessageCircleQuestion size={16} className={iconLook} />}
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          {capture && p.app ? (
            <p className="flex items-center gap-1.5 text-fg">
              {control ? 'Control' : 'Capture'} <AppIcon bundle={p.app.bundle} /> {p.app.name}
            </p>
          ) : (
            titled && <p className="text-fg">{under ? <Refs text={title} /> : title}</p>
          )}
          {under && <p className="text-muted">{under}</p>}
          {(!permission || capture) && p.reason && (
            <p className="text-muted">
              <Refs text={p.reason} />
            </p>
          )}
          {p.command && !capture && (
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
      {/* Room for a focused button's ring, which the fold would cut. */}
      <div className="-mx-1 -mb-1">
        <Unfold open={!ended} className="flex flex-col gap-3 px-1 pt-3 pb-1 empty:hidden">
          {needsAccessibility && (
            <div className="flex items-center gap-2 rounded-md bg-surface px-2.5 py-1.5 text-muted">
              <TriangleAlert size={14} className="shrink-0 text-warning-text" />
              <span className="min-w-0 flex-1 text-fg">Needs Accessibility</span>
              <button type="button" onClick={() => void openGrantWindow('accessibility')} className="shrink-0 text-accent hover:underline">
                Open
              </button>
            </div>
          )}
          {shown}
        </Unfold>
      </div>
      <Unfold open={!!ended} className="pt-3 pl-6">
        {ended}
      </Unfold>
      {footer && <div className="-mx-1 mt-3 border-t border-border px-1 pt-2">{footer}</div>}
    </div>
  );
}
