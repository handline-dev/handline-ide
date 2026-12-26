// Settings > Agent defaults > Mac apps: the apps always allowed, each taken off by its ×, and how many captures agents took this week.
import { useRead, useWrite } from '@handline/app-data';
import { Eye, MousePointer2, X } from 'lucide-react';
import { Row } from '#src/settings/RegistryRow.tsx';
import { SandboxAlways } from '#src/settings/SandboxAlways.tsx';
import { AppIcon } from '#src/ui/AppIcon.tsx';

export function ScreenCapture({ show }: { show: () => void }) {
  return (
    <section className="flex flex-col">
      <h2 className="pb-1 text-xs font-medium text-muted">Mac apps</h2>
      <AlwaysAllowed />
      <SandboxAlways />
      <Captures show={show} />
    </section>
  );
}

/** The apps any agent captures with no ask; × takes one off at once, and its next capture asks again. None, no row. */
function AlwaysAllowed() {
  const apps = useRead('screen.always', {}).data?.apps ?? [];
  const remove = useWrite('screen.always_remove');
  const drop = (bundle: string) => remove.mutate({ bundle });
  if (!apps.length) return null;
  return (
    <Row label="Always allowed">
      <ul style={{ gridTemplateColumns: 'repeat(4, auto)' }} className="grid min-w-0 items-center gap-x-2">
        {apps.map((a) => (
          <li key={a.bundle} className="col-span-4 grid min-h-8 grid-cols-subgrid items-center">
            <AppIcon bundle={a.bundle} />
            <span className="min-w-0 truncate pr-2 text-fg">{a.name}</span>
            <span className="flex shrink-0 items-center gap-1 text-xs text-muted">
              {a.kind === 'control' ? <MousePointer2 size={14} /> : <Eye size={14} />}
              {a.kind === 'control' ? 'Control' : 'Capture'}
            </span>
            <button
              type="button"
              aria-label={`Remove ${a.name}`}
              onClick={() => drop(a.bundle)}
              className="rounded p-1 text-muted hover:text-fg"
            >
              <X size={14} />
            </button>
          </li>
        ))}
      </ul>
    </Row>
  );
}

/** How many captures agents took since Monday, and Show for the list. */
function Captures({ show }: { show: () => void }) {
  const caps = useRead('screen.history', {}).data?.captures;
  const since = useRead('spend.week', {}).data?.since;
  if (!caps) return null;
  const n = since ? caps.filter((c) => Date.parse(c.at) / 1000 >= since).length : caps.length;
  return (
    <Row
      label="Captures"
      end={
        <button type="button" onClick={show} className="text-accent hover:text-fg">
          Show
        </button>
      }
    >
      <span className="tabular-nums text-fg">{n} this week</span>
    </Row>
  );
}
