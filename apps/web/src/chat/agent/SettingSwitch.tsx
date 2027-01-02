// A change of model or effort under a running session, on the Mac: the question before it goes now, the chat bar's buttons, and the
// line and steps the task page and the agent's settings draw.
import { type BarAction } from '@handline/app-core/agents';
import { type SwitchTarget, switchConfirmOf, switchName, useNameOf, useSettingSwitch, useSwitchSteps } from '@handline/app-data';
import { ArrowRightLeft, RotateCw, X } from 'lucide-react';
import { useEffect, useRef } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { confirmAt } from '#src/ui/confirmAt.tsx';
import { uuid } from '#src/ui/uuid.ts';
import { Mark } from '#src/workspace/MoveSteps.tsx';

/** Asking and switching for `agent`. The question goes with the button it stands on. */
export function useSwitchAsk(agent: string) {
  const sw = useSettingSwitch(agent);
  const nameOf = useNameOf();
  const asking = useRef<AbortController | null>(null);
  // It goes too once the switch it was about moved on, where what held its button stays.
  useEffect(() => () => asking.current?.abort(), [sw.switch?.step, sw.offered]);
  const confirm = (anchor: HTMLElement, { to, turn }: { to: string; turn: boolean }) => {
    asking.current = new AbortController();
    const words = switchConfirmOf({ agent: nameOf(agent), to, turn });
    return confirmAt(anchor, { ...words, icon: <ArrowRightLeft />, signal: asking.current.signal });
  };
  return {
    ...sw,
    /** A pick of `target`: made at once during a turn, which it waits out, and asked about first otherwise. */
    pick: async (anchor: HTMLElement | null, target: SwitchTarget, write: () => void) => {
      if (!sw.asks) return write();
      if (anchor && (await confirm(anchor, { to: switchName(target, sw.names), turn: false }))) write();
    },
    /** Switch now: `to` names what it switches to. */
    askNow: async (anchor: HTMLElement, to: string) => {
      if (await confirm(anchor, { to, turn: sw.turn })) await sw.now(uuid());
    },
  };
}

type SwitchBarAction = Extract<BarAction, 'switch_now' | 'cancel_switch' | 'try_switch' | 'dismiss_switch'>;

export const isSwitchAction = (action: BarAction): action is SwitchBarAction => action.endsWith('_switch') || action === 'switch_now';

/** One button of the switch's bar. */
export function SwitchAction({ agent, action }: { agent: string; action: SwitchBarAction }) {
  const sw = useSwitchAsk(agent);
  const now = sw.switch;
  if (!now) return null;
  if (action === 'switch_now')
    return (
      <Button
        variant="primary"
        icon={<ArrowRightLeft />}
        busy={sw.nowBusy}
        disabled={sw.cancelBusy}
        onClick={(e) => void sw.askNow(e.currentTarget, sw.to)}
      >
        Switch now
      </Button>
    );
  if (action === 'cancel_switch')
    return (
      <Button busy={sw.cancelBusy} disabled={sw.nowBusy} onClick={() => void sw.cancel(uuid())}>
        Cancel
      </Button>
    );
  if (action === 'try_switch')
    return (
      <Button variant="primary" icon={<RotateCw />} onClick={(e) => void sw.pick(e.currentTarget, now, () => sw.again(now))}>
        Try again
      </Button>
    );
  return (
    <Button icon={<X />} busy={sw.dismissBusy} onClick={() => now.action !== undefined && sw.dismiss(now.action)}>
      Dismiss
    </Button>
  );
}

/** The muted line of a switch: what it goes to, and while it waits, Switch now and Cancel, which stay together when the line wraps. */
export function SwitchLine({ agent }: { agent: string }) {
  const sw = useSwitchAsk(agent);
  const now = sw.switch;
  // A step under way lists its steps; the one that waits for the turn has none.
  const waits = useSwitchSteps(agent, now, sw.to).length === 0;
  if (!now || now.step === 'failed') return null;
  return (
    <span className="flex flex-wrap items-center gap-2 text-xs text-muted">
      {/* eslint-disable-next-line handline/copy -- the agreed words */}
      <span>{waits ? `Switching to ${sw.to} · when this turn ends` : `Switching to ${sw.to}`}</span>
      {waits && sw.offered && (
        <span className="flex gap-2">
          <Button
            variant="primary"
            size="sm"
            icon={<ArrowRightLeft />}
            busy={sw.nowBusy}
            disabled={sw.cancelBusy}
            onClick={(e) => void sw.askNow(e.currentTarget, sw.to)}
          >
            Switch now
          </Button>
          <Button size="sm" busy={sw.cancelBusy} disabled={sw.nowBusy} onClick={() => void sw.cancel(uuid())}>
            Cancel
          </Button>
        </span>
      )}
    </span>
  );
}

/** The steps of a switch under way, drawn as the Runs on row draws a move's. */
export function SwitchSteps({ agent }: { agent: string }) {
  const sw = useSettingSwitch(agent);
  const steps = useSwitchSteps(agent, sw.switch, sw.to);
  if (!steps.length) return null;
  return (
    <ul className="flex basis-full flex-col gap-1.5 py-1">
      {steps.map((s) => (
        <li key={s.step} className={`flex items-center gap-2 ${s.state === 'next' ? 'text-muted' : 'text-fg'}`}>
          <Mark state={s.state} />
          <span>{s.words}</span>
        </li>
      ))}
    </ul>
  );
}
