// The Switch modal of a move to another tool's account: where the agent runs now, the account it moves to, and the model it runs there.
import { roomLeft } from '@handline/app-core/usage';
import { effortLabel, listedModel, modelGroups, modelWord, type ToolModel } from '@handline/app-core/shared';
import { loggedInOn, useAccounts, useAgentDetail, useAgentDevice, useAgentOptions, useNameOf, useWrite } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import type { Account } from '@handline/client';
import { ArrowLeftRight, Check } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import { Button, useAction } from '#src/ui/Button.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { FoldChevron } from '#src/ui/FoldChevron.tsx';
import { Unfold } from '#src/ui/Grow.tsx';
import { answered } from '#src/ui/guard.ts';
import { Spinner } from '#src/ui/Loading.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';
import { useNarrow } from '#src/ui/narrow.ts';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';
import { useAccountLabel } from '#src/usage/AccountName.tsx';
import { useLoginSteps } from '#src/usage/LoginSteps.tsx';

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
type Choice = { picked?: string; closest?: Suggested; disabled: boolean; onPick: (id: string) => void };

function ModelRow({ m, picked, closest, disabled, onPick }: { m: ToolModel } & Choice) {
  const on = m.id === picked;
  // Only the daemon knows the effort a move writes, and it says it for its suggestion alone: the agent's effort read here is the one its model now takes, not the one it is set to.
  const runsAt = closest?.model === m.id && m.efforts.length ? closest.effort : '';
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

const SWITCH_GO = { label: 'Log in and switch', icon: <ArrowLeftRight /> };

function MoveSwitch({
  agent,
  to,
  hold,
  close,
}: {
  agent: string;
  to: Account;
  /** Takes what a dismissal does here: false stays open. */
  hold: (answer: () => boolean) => void;
  /** With `true` once the agent moved; with nothing it is a dismissal, which `hold` answers. */
  close: (moved?: true) => void;
}) {
  const nameOf = useNameOf();
  const label = useAccountLabel();
  const narrow = useNarrow();
  const detail = useAgentDetail(agent).data;
  const read = useAgentOptions(agent);
  const options = read.data;
  const accounts = useAccounts().data?.accounts;
  const now = accounts?.find((a) => a.name === detail?.account);
  const clockNow = useNow();
  const weekLeft = roomLeft(to.weekly, to.age_s, clockNow);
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
  const device = useAgentDevice(agent);
  const login = useLoginSteps();
  const [failed, setFailed] = useState<string>();
  // The daemon's word as it is now: after a login whose move was refused, the next press only moves.
  const missing = !!device && !loggedInOn(accounts?.find((a) => a.name === to.name) ?? to, device);
  const offline = missing && !device.online; // its row says so
  const notThere = offline ? `${device.name} is offline` : `Not logged in on ${device?.name}`;
  const { cancel } = login;
  useEffect(() =>
    hold(() => {
      cancel?.();
      return !cancel && !call.busy;
    }),
  );
  const logIn = async (): Promise<boolean> => {
    setFailed(undefined);
    if (!missing) return true;
    login.begin();
    try {
      const { end } = await login.run({ account: to.name, vendor: to.vendor, machine: device.id }, { size: 'lg', go: SWITCH_GO });
      if (end !== 'done' && end !== 'cancelled') setFailed(end.failed);
      return end === 'done';
    } finally {
      login.hide();
    }
  };
  const go = async (model: string) => {
    let moved = false;
    await call.go(async () => {
      if (!(await logIn())) return;
      await send.mutateAsync({ agent, account: to.name, model });
      moved = true;
    });
    if (moved) close(true);
  };
  const note = <span className={`text-sm text-muted ${narrow ? 'block pt-3' : 'mr-auto self-center'}`}>New conversation when idle</span>;
  if (login.steps) return login.steps;
  return (
    <ModalFrame
      title={`Switch ${nameOf(agent)} to ${group?.title ?? to.vendor}?`}
      size="lg"
      onClose={() => close()}
      footer={
        <>
          {!narrow && note}
          <Button disabled={call.busy} onClick={() => close()}>
            Cancel
          </Button>
          <Button
            variant="primary"
            icon={<ArrowLeftRight />}
            disabled={!picked || offline}
            busy={call.busy}
            onClick={() => picked && void go(picked)}
          >
            {missing ? SWITCH_GO.label : 'Switch'}
          </Button>
        </>
      }
    >
      <Row name="Now" tool={now?.vendor}>
        {detail && (detail.account ? label(detail.account) : <span className="text-muted">No account yet</span>)}
        <span className="text-muted">{[runs, effort && effortLabel(effort)].filter(Boolean).map((w) => ` · ${w}`)}</span>
      </Row>
      <Row name="Move to" tool={to.vendor} end={missing ? notThere : weekLeft !== null && `Week ${weekLeft}% left`}>
        {to.label}
      </Row>
      {failed !== undefined && <p className="pt-2 break-words text-danger">Login failed: {failed}</p>}
      {!group && (
        <div className="flex h-9 items-center text-muted">{read.isFetching ? <Spinner label="Loading models" /> : 'No models listed'}</div>
      )}
      {group && (
        <ModelList
          short={group.short}
          more={group.more}
          picked={picked}
          closest={suggested && runs ? { ...suggested, like: runs } : undefined}
          disabled={call.busy}
          onPick={setChosen}
        />
      )}
      {narrow && note}
    </ModalFrame>
  );
}

/** Opens the Switch modal for moving `agent` to `to`, another tool's account. It stays open while the move is sent, and when it is refused. */
export function openMoveSwitch(agent: string, to: Account) {
  const g = answered();
  void openModal<true>((close) => <MoveSwitch agent={agent} to={to} hold={g.hold} close={close} />, g.options);
}
