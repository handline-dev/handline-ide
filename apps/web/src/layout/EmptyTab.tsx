// A new tab's launcher (Workspace's panes): the tab bar's + list, and New workspace first while there is no agent.
import { useAgents } from '@handline/app-data';
import { Plus } from 'lucide-react';
import type { ReactNode } from 'react';
import { askFocus } from '#src/chat/focusAsked.ts';
import { goAgent } from '#src/layout/openTab.tsx';
import { newWorkspace } from '#src/NewWorkspace.tsx';
import { useOnboarding, useOnboardingOpen } from '#src/onboarding/data/progress.ts';
import { Button } from '#src/ui/Button.tsx';

type Item = { kind: string; label: string; icon?: ReactNode };

export function EmptyTab({ items, onPick }: { items: Item[]; onPick: (kind: string) => void }) {
  const list = useAgents();
  const none = list.isSuccess && !list.data.agents.length;
  // The sidebar's setup card holds the one blue button while setup is unfinished.
  const setupCard = useOnboarding().cardVisible;
  const onboardingOpen = useOnboardingOpen();
  const setupShown = setupCard && !onboardingOpen;
  const add = () =>
    void newWorkspace().then((made) => {
      if (!made) return;
      askFocus(made.lead);
      goAgent(made.lead);
    });
  return (
    <div className="m-auto flex max-h-full flex-col items-center gap-3 overflow-y-auto py-4">
      <div className="flex w-60 flex-col gap-2">
        {none && (
          <Button variant={setupShown ? 'soft' : 'primary'} size="lg" icon={<Plus />} className="justify-start" onClick={add}>
            New workspace
          </Button>
        )}
        {items.map((k) => (
          <Button key={k.kind} variant="soft" size="lg" className="justify-start" onClick={() => onPick(k.kind)}>
            {k.icon}
            {k.label}
          </Button>
        ))}
      </div>
    </div>
  );
}
