// An agent page's "This Mac" row: only while the agent captures windows (hl screen) and this Mac has no Screen Recording for the app.
import { useRead } from '@handline/app-data';
import { ArrowRight, TriangleAlert } from 'lucide-react';
import { Section } from '#src/settings/RegistryRow.tsx';
import { useMacGrants } from '#src/settings/data/macGrants.ts';
import { openSettings } from '#src/settings/open.ts';

export function CaptureGrant({ agent }: { agent: string }) {
  const grants = useMacGrants();
  const missing = grants.shown && !grants.on.screen;
  const captures = useRead('screen.history', { limit: 500 }, { enabled: missing }).data?.captures ?? [];
  if (!missing || !captures.some((c) => c.agent === agent)) return null;
  return (
    <Section title="This Mac">
      <div className="flex min-h-11 items-center gap-2 border-b border-border py-1.5 text-sm">
        <TriangleAlert size={14} className="shrink-0 text-warning-text" />
        <span className="min-w-0 flex-1 text-fg">Window capture needs Screen Recording</span>
        <button
          type="button"
          onClick={() => openSettings({ section: 'permissions' })}
          className="flex shrink-0 items-center gap-1 text-accent hover:underline"
        >
          Permissions
          <ArrowRight size={14} />
        </button>
      </div>
    </Section>
  );
}
