// The Switch modal of a move to another tool's account: where the agent runs now, the account it moves to, and the model it runs there.
import { effortLabel, listedModel, modelGroups, modelWord, type ToolModel } from '@handline/app-core/shared';
import { useAccounts, useAgentDetail, useAgentOptions, useNameOf, useWrite } from '@handline/app-data';
import type { Account } from '@handline/client';
import { ArrowLeftRight, Check } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { Button, useAction } from '#src/ui/Button.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { FoldChevron } from '#src/ui/FoldChevron.tsx';
import { Unfold } from '#src/ui/Grow.tsx';
import { guarded } from '#src/ui/guard.ts';
import { Spinner } from '#src/ui/Loading.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';
import { useNarrow } from '#src/ui/narrow.ts';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';
import { useAccountLabel } from '#src/usage/AccountName.tsx';

function Row({ name, tool, children, end }: { name: string; tool?: string; children: ReactNode; end?: ReactNode }) {
  return (
    <div className="flex min-h-10 items-center gap-2 border-b border-border">
      <span className="w-20 shrink-0 text-muted">{name}</span>
      <span className="grid w-4 shrink-0 place-items-center">{tool && <ToolLogo tool={tool} brand />}</span>
      <span className="min-w-0 flex-1 truncate">{children}</span>
      {end && <span className="shrink-0 text-muted tabular-nums">{end}</span>}
    </div>
  );
}

/** What the daemon suggests for the move: its model of the same tier as `like`, the one that runs now, and the effort it runs at. */
type Suggested = { model: string; effort: string; like: string };
type Choice = { picked?: string; effort: string; closest?: Suggested; disabled: boolean; onPick: (id: string) => void };

function ModelRow({ m, picked, effort, closest, disabled, onPick }: { m: ToolModel } & Choice) {
  const on = m.id === picked;
  // Only an effort that is sure: the agent's when the model takes it, else what the daemon says for its suggestion.
  const runsAt = m.efforts.includes(effort) ? effort : closest?.model === m.id && m.efforts.length ? closest.effort : '';
  return (
    <label
      className={`relative flex h-9 shrink-0 items-center gap-2 rounded-md px-2.5 has-focus-visible:ring-2 has-focus-visible:ring-accent has-focus-visible:ring-inset ${on ? 'bg-selected' : 'hover:bg-hover/30'}`}
    >
      <input
        type="radio"
        name="switch-model"
        checked={on}
        disabled={disabled}
        onChange={() => onPick(m.id)}
        className="absolute inset-0 opacity-0"
      />
      <span className="w-4 shrink-0">{on && <Check size={16} aria-hidden />}</span>
      <span className="truncate">{modelWord(m.id, m)}</span>
      {closest?.model === m.id && <span className="shrink-0 text-xs text-muted">Closest to {closest.like}</span>}
      {on && runsAt && <span className="ml-auto shrink-0">{effortLabel(runsAt)} effort</span>}
    </label>
  );
}

/** The tool's short list as radio rows, the rest unfolding under "More models". */
function ModelList({ short, more, ...choice }: { short: ToolModel[]; more: ToolModel[] } & Choice) {
  const [open, setOpen] = useState(() => more.some((m) => m.id === choice.picked));
  const keep = useKeepPlace(open);
  // Folded over the picked model, the button names it, so Switch never sends one that is out of sight.
  const under = open ? undefined : more.find((m) => m.id === choice.picked);
  return (
    <div role="radiogroup" aria-label="Model" className="flex flex-col">
      <span className="flex h-9 shrink-0 items-center text-muted">Model</span>
      {short.map((m) => (
        <ModelRow key={m.id} m={m} {...choice} />
      ))}
      {more.length > 0 && (
        <button
          {...keep}
          type="button"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
          className="flex h-9 shrink-0 items-center gap-2 rounded-md px-2.5 text-muted outline-none hover:bg-hover/30 focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-inset"
        >
          <span className="w-4 shrink-0">
            <FoldChevron open={open} />
          </span>
          More models
          {under && <span className="ml-auto truncate text-fg">{modelWord(under.id, under)}</span>}
        </button>
      )}
      <Unfold open={open}>
        {more.map((m) => (
          <ModelRow key={m.id} m={m} {...choice} />
        ))}
      </Unfold>
    </div>
  );
}

type Move = (p: { agent: string; account: string; model: string }) => Promise<unknown>;

function MoveSwitch({
  agent,
  to,
  weekLeft,
  move,
  close,
}: {
  agent: string;
  to: Account;
  weekLeft?: number;
  move: (send: Move, model: string) => Promise<unknown>;
  close: () => void;
}) {
  const nameOf = useNameOf();
  const label = useAccountLabel();
  const narrow = useNarrow();
  const detail = useAgentDetail(agent).data;
  const read = useAgentOptions(agent);
  const options = read.data;
  const now = useAccounts().data?.accounts.find((a) => a.name === detail?.account);
  const send = useWrite('agent.move', agent);
  const call = useAction();
  const [chosen, setChosen] = useState<string>();
  const models = options?.tool_models ?? [];
  const group = modelGroups({ models, tools: [to.vendor], own: to.vendor, model: null, efforts: [] }).at(0);
  // The suggestion follows the agent's model, which may have changed since the options were read: nothing is picked until they are read anew.
  const suggested = read.isFetching ? undefined : options?.move_models?.find((m) => m.tool === to.vendor);
  const first = read.isFetching ? undefined : (suggested?.model ?? group?.short.at(0)?.id ?? group?.more.at(0)?.id);
  const picked = chosen ?? first;
  const model = detail?.settings?.model ?? detail?.model;
  const effort = detail?.settings?.effort ?? detail?.effort ?? '';
  const runs = model ? modelWord(model, listedModel(models, model)) : '';
  const go = (id: string) => void call.go(() => move(send.mutateAsync, id)).then((ok) => ok && close());
  const note = <span className={`text-sm text-muted ${narrow ? 'block pt-3' : 'mr-auto self-center'}`}>New conversation when idle</span>;
  return (
    <ModalFrame
      title={`Switch ${nameOf(agent)} to ${group?.title ?? to.vendor}?`}
      size="lg"
      onClose={close}
      footer={
        <>
          {!narrow && note}
          <Button disabled={call.busy} onClick={close}>
            Cancel
          </Button>
          <Button variant="primary" icon={<ArrowLeftRight />} disabled={!picked} busy={call.busy} onClick={() => picked && go(picked)}>
            Switch
          </Button>
        </>
      }
    >
      <Row name="Now" tool={now?.vendor}>
        {detail?.account && label(detail.account)}
        <span className="text-muted">{[runs, effort && effortLabel(effort)].filter(Boolean).map((w) => ` · ${w}`)}</span>
      </Row>
      <Row name="Move to" tool={to.vendor} end={weekLeft !== undefined && `Week ${weekLeft}% left`}>
        {to.label}
      </Row>
      {!group && (
        <div className="flex h-9 items-center text-muted">{read.isFetching ? <Spinner label="Loading models" /> : 'No models listed'}</div>
      )}
      {group && (
        <ModelList
          short={group.short}
          more={group.more}
          picked={picked}
          effort={effort}
          closest={suggested && runs ? { ...suggested, like: runs } : undefined}
          disabled={call.busy}
          onPick={setChosen}
        />
      )}
      {narrow && note}
    </ModalFrame>
  );
}

/** Opens the Switch modal for moving `agent` to `to`, another tool's account with `weekLeft` percent of its week left, when read. It stays open while the move is sent, and when it is refused. */
export function openMoveSwitch(agent: string, to: Account, weekLeft?: number) {
  const g = guarded((send: Move, model: string) => send({ agent, account: to.name, model }));
  void openModal<void>((close) => <MoveSwitch agent={agent} to={to} weekLeft={weekLeft} move={g.run!} close={() => close()} />, g.options);
}
