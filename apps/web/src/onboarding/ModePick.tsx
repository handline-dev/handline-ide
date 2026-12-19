// The first screen of a fresh install: Town and IDE side by side as pictures; one click picks the mode, and the setup steps open over it.
import { ArrowRight, Link2 } from 'lucide-react';
import { joinWithLink } from '#src/connection/join.tsx';
import { shell } from '#src/shell.ts';
import type { AppMode } from '#src/layout/appMode.ts';
import { useLayer } from '#src/ui/layers.tsx';
import { pickMode, useModePickOpen } from '#src/onboarding/data/progress.ts';
import { Button } from '#src/ui/Button.tsx';

const MODES: { mode: AppMode; name: string; line: string; picture: string }[] = [
  {
    mode: 'town',
    name: 'Town',
    line: 'An office you walk around',
    picture: `${import.meta.env.BASE_URL}first/town.png`,
  },
  { mode: 'ide', name: 'IDE', line: 'Chats, tasks and terminals in lists', picture: `${import.meta.env.BASE_URL}first/ide.png` },
];

export function ModePick({ resumeStep }: { resumeStep: number }) {
  return useModePickOpen() ? <Screen resumeStep={resumeStep} /> : null;
}

function Screen({ resumeStep }: { resumeStep: number }) {
  useLayer({ mustAnswer: true, cover: 'drag' });
  return (
    <div className="fixed inset-x-0 top-0 bottom-7 z-50 flex flex-col items-center justify-center gap-6 overflow-y-auto bg-bg p-6 text-fg">
      <h1 className="text-center text-2xl font-semibold">Town or IDE</h1>
      {/* eslint-disable-next-line no-restricted-syntax -- the first screen fills the window, never a pane */}
      <div className="grid w-full max-w-5xl grid-cols-1 gap-6 md:grid-cols-2">
        {MODES.map((m) => (
          <div key={m.mode} className="flex flex-col gap-3 rounded-lg border border-border p-4">
            <button type="button" aria-label={`Use ${m.name}`} onClick={() => pickMode(m.mode, resumeStep)} className="rounded-md">
              <img src={m.picture} alt="" className="aspect-video w-full rounded-md border border-border object-cover object-left-top" />
            </button>
            <div className="flex flex-col">
              <span className="text-lg font-semibold">{m.name}</span>
              <span className="text-sm text-muted">{m.line}</span>
            </div>
            <Button
              variant="primary"
              size="lg"
              icon={<ArrowRight />}
              iconEnd
              className="self-end"
              onClick={() => pickMode(m.mode, resumeStep)}
            >
              Use {m.name}
            </Button>
          </div>
        ))}
      </div>
      {shell()?.joinCluster && (
        <div className="flex items-center gap-2 text-sm text-muted">
          <Link2 size={14} />
          Got an invite?
          <Button size="sm" onClick={() => void joinWithLink()}>
            Join with a link
          </Button>
        </div>
      )}
    </div>
  );
}
