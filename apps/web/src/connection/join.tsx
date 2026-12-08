// Join with a link: the link and Join; a Mac joins On. Joined, it lands on that cluster's Cluster page with its own row lit.

import { useState, type SubmitEvent } from 'react';
import { shell } from '#src/shell.ts';
import { HERE, lightDevice } from '#src/settings/data/litDevice.ts';
import { openSettings } from '#src/settings/open.ts';
import { toast } from '#src/ui/toast.tsx';
import { useAction } from '#src/ui/Button.tsx';
import { Input } from '#src/ui/Field.tsx';
import { confirm, openModal } from '#src/ui/modal.tsx';
import { StepModal } from '#src/ui/StepModal.tsx';

/** Join with a link; `link` given (a link the app was opened with) is filled in, and joins only once the person presses Join. */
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
  const [link, setLink] = useState(given);
  const call = useAction();
  const join = () => {
    if (!link.trim()) return;
    void call.go(async () => {
      const r = await shell()?.joinCluster?.({ link: link.trim() });
      if (!r) throw new Error('only the desktop app joins with a link');
      if (!r.ok) throw new Error(r.message);
      landOn(r);
    });
  };
  const submit = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    join();
  };
  return (
    <StepModal
      title="Join with a link"
      size="md"
      onClose={close}
      step={0}
      steps={[
        {
          body: (
            <form onSubmit={submit} className="flex flex-col gap-3 pb-1">
              <Input autoFocus value={link} onChange={(e) => setLink(e.target.value)} aria-label="Link" placeholder="Link" />
            </form>
          ),
          next: { label: 'Join', onClick: join, disabled: !link.trim(), busy: call.busy },
        },
      ]}
    />
  );
}

/** Asks, then has this Mac leave cluster `id` ('' for the one its own home joined). */
export const leaveCluster = (id: string, name: string) =>
  confirm({
    title: `Leave ${name}?`,
    message: id
      ? `This Mac stops showing ${name}'s work and running its agents.`
      : `This Mac stops running ${name}'s agents and goes back to its own board.`,
    confirmText: 'Leave',
    danger: true,
    run: async () => {
      const r = await shell()?.leaveCluster?.(id);
      if (r && !r.ok) throw new Error(r.message);
      toast(`Left ${name}`);
    },
  });
