// Join with a link: the link, then how this computer joins; joined, it lands on that cluster's Cluster page with its own row lit. A link the
// app was opened with starts at the second step; a Run refused says why in a last step.
import { why } from '@handline/app-data';
import { Cpu, Monitor, TriangleAlert } from 'lucide-react';
import { useState, type SubmitEvent } from 'react';
import { shell } from '#src/shell.ts';
import { HERE, lightDevice } from '#src/settings/data/litDevice.ts';
import { openSettings } from '#src/settings/open.ts';
import { toast } from '#src/ui/toast.tsx';
import { useAction } from '#src/ui/Button.tsx';
import { ChoiceCards } from '#src/ui/ChoiceCards.tsx';
import { Input } from '#src/ui/Field.tsx';
import { openModal } from '#src/ui/modal.tsx';
import { StepModal } from '#src/ui/StepModal.tsx';

type How = 'control' | 'run';

/** Join with a link, from its first step; `link` given (a link the app was opened with) starts at the choice, where nothing is picked
 * for the person: the link came from a page, so it joins only once they pick and press Join. */
export function joinWithLink(link?: string): Promise<void> {
  return openModal<boolean>((close) => <JoinFlow link={link ?? ''} close={() => close(true)} />).then(() => undefined);
}

function JoinFlow({ link: given, close }: { link: string; close: () => void }) {
  const landOn = (c: { id: string; name: string }) => {
    close();
    toast(`Joined ${c.name}`);
    openSettings({ section: 'devices', cluster: c.id });
    lightDevice(HERE);
  };
  const [step, setStep] = useState(given ? 1 : 0);
  const [link, setLink] = useState(given);
  const [how, setHow] = useState<How | null>(null);
  const [warning, setWarning] = useState('');
  const call = useAction();
  const join = () =>
    void call.go(async () => {
      const r = await shell()?.joinCluster?.({ link: link.trim(), ...(how === 'run' ? { lending: 'run' as const } : {}) });
      if (!r) throw new Error('only the desktop app joins with a link');
      if (!r.ok && r.code !== 'cannot_run') throw new Error(r.message);
      if (r.ok) return landOn(r);
      setWarning(r.message);
      setStep(2);
    });
  const next = () => {
    if (!link.trim()) return;
    call.reset();
    setStep(1);
  };
  const submitStep = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    next();
  };
  return (
    <StepModal
      title="Join with a link"
      description={step === 0 ? 'On the other computer, copy the link from Settings › Devices › Connect a device.' : undefined}
      size="md"
      onClose={close}
      step={step}
      steps={[
        {
          body: (
            <form onSubmit={submitStep} className="pb-1">
              <Input autoFocus value={link} onChange={(e) => setLink(e.target.value)} aria-label="Link" placeholder="Link" />
            </form>
          ),
          next: { label: 'Next', onClick: next, disabled: !link.trim() },
        },
        {
          body: (
            <div className="flex flex-col gap-3 pb-1">
              <ChoiceCards
                label="How this computer joins"
                value={how}
                onPick={setHow}
                cards={[
                  { value: 'control', icon: Monitor, label: 'Control from here' },
                  { value: 'run', icon: Cpu, label: 'Run agents here' },
                ]}
              />
              {!!call.error && (
                <p className="text-sm text-danger" role="alert">
                  {why(call.error)}
                </p>
              )}
            </div>
          ),
          back: {
            label: 'Back',
            onClick: () => {
              call.reset();
              setStep(0);
            },
            disabled: call.busy,
          },
          next: { label: 'Join', onClick: join, disabled: !how, busy: call.busy },
        },
        {
          finish: { icon: TriangleAlert, tone: 'warning' },
          body: warning,
        },
      ]}
    />
  );
}
