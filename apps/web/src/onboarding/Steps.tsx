// The Sign in step: one row per AI tool on this Mac, the signed-in ones first and ticked; the button signs in or uses what is ticked.
import { Download, ExternalLink } from 'lucide-react';
import { useKept } from '@handline/app-react';
import { InstallButton, Installing } from '#src/install/install.tsx';
import { useAiTools } from '#src/onboarding/data/progress.ts';
import type { AiRow } from '#src/onboarding/data/steps.ts';
import { StepView, useStepNav, type Primary } from '#src/onboarding/StepView.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { LoginCode } from '#src/onboarding/LoginCode.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

const VENDOR: Record<string, { name: string; mark: string; tone: string }> = {
  claude: { name: 'Claude Code', mark: 'CC', tone: 'bg-warning text-bg' },
  codex: { name: 'Codex', mark: 'CX', tone: 'bg-fg text-bg' },
};
export const vendorOf = (v: string) => VENDOR[v] ?? { name: v, mark: v.slice(0, 2).toUpperCase(), tone: 'bg-fg text-bg' };

export function Mark({ vendor, small }: { vendor: string; small?: boolean }) {
  const v = vendorOf(vendor);
  return (
    <span
      className={`flex shrink-0 items-center justify-center rounded-sm font-semibold ${v.tone} ${small ? 'size-4 text-xs' : 'size-7 text-xs'}`}
    >
      {v.mark}
    </span>
  );
}

const signedIn = (r: AiRow) => r.state === 'ready' || r.state === 'found';

/** The rows shown: every tool installed or signed in, and Claude Code always, with Install when it is missing; signed-in ones first. */
export function signInRows(rows: AiRow[]): AiRow[] {
  const shown = rows.filter((r) => r.installed || r.state !== 'none' || r.vendor === 'claude');
  return [...shown.filter(signedIn), ...shown.filter((r) => !signedIn(r))];
}

export function AiStep() {
  const nav = useStepNav();
  const ai = useAiTools();
  const rows = signInRows(ai.rows);
  // The rows the person flipped: one signed in (or signing in) starts ticked, the rest unticked.
  const [flipped, setFlipped] = useKept<string[]>('onboarding:signin', []);
  const ticked = (r: AiRow) => r.state === 'ready' || (r.installed && (r.state !== 'none') !== flipped.includes(r.vendor));
  const toggle = (v: string) => setFlipped(flipped.includes(v) ? flipped.filter((x) => x !== v) : [...flipped, v]);
  const run = (p: Promise<unknown>) => p.catch((e: unknown) => toastFailed('Not signed in', e));
  const logIn = (vendor: string) =>
    run(
      ai.logIn(vendor).then((s) => {
        if (s && !s.browserOpened) window.open(s.url, '_blank', 'noopener,noreferrer');
      }),
    );
  const picked = rows.filter(ticked);
  const waiting = picked.find((r) => r.state !== 'ready');
  const lastWaiting = picked.filter((r) => r.state !== 'ready').length === 1;
  const primary: Primary = !waiting
    ? { label: 'Next', disabled: picked.length === 0, onClick: nav.next }
    : waiting.state === 'found' && waiting.adoptable && waiting.source
      ? {
          label: 'Next',
          busy: ai.busy,
          // Used as it is; the step moves on when nothing else ticked waits.
          onClick: () => void run(ai.adopt(waiting.vendor, waiting.source!).then(() => lastWaiting && nav.next())),
        }
      : waiting.vendor === 'claude'
        ? {
            label: 'Authorize Claude in browser',
            icon: <ExternalLink />,
            busy: ai.busy || waiting.state === 'logging_in',
            onClick: () => void logIn('claude'),
          }
        : {
            label: `Sign in to ${vendorOf(waiting.vendor).name}`,
            busy: ai.busy || waiting.state === 'logging_in',
            onClick: () => void logIn(waiting.vendor),
          };
  const login = waiting && ai.loginOf(waiting.vendor);
  return (
    <StepView title="Sign in" primary={primary}>
      {ai.loading && <Spinner size={16} className="text-muted" />}
      {rows.map((r) => (
        <ToolRow
          key={r.vendor}
          row={r}
          ticked={ticked(r)}
          onToggle={r.state === 'ready' || !r.installed ? undefined : () => toggle(r.vendor)}
        />
      ))}
      {login?.deviceCode && (
        <p className="text-xs text-muted">
          Code: <code className="font-mono text-fg">{login.deviceCode}</code>
        </p>
      )}
      {login && !login.deviceCode && (
        <>
          {login.browserOpened && (
            <a
              href={login.url}
              target="_blank"
              rel="noopener noreferrer"
              className="flex items-center gap-1 self-start text-xs text-muted hover:text-fg hover:underline"
            >
              <ExternalLink size={12} />
              Sign-in page
            </a>
          )}
          <LoginCode account={login.account} loginId={login.loginId} />
        </>
      )}
    </StepView>
  );
}

const NOTE: Record<AiRow['state'], string> = {
  ready: '',
  found: 'Signed in on this Mac',
  logging_in: 'Finish in your browser',
  none: 'Not signed in',
};

function ToolRow({ row, ticked, onToggle }: { row: AiRow; ticked: boolean; onToggle?: () => void }) {
  const name = vendorOf(row.vendor).name;
  const ready = row.state === 'ready';
  return (
    <div className={`flex flex-col rounded-md border ${ticked ? 'border-accent bg-selected' : 'border-border'}`}>
      <label className={`flex items-center gap-3 px-3 py-2.5 ${onToggle ? 'cursor-pointer' : ''}`}>
        <input
          type="checkbox"
          aria-label={name}
          checked={ticked}
          disabled={!onToggle}
          onChange={() => onToggle?.()}
          className="size-4 shrink-0 accent-accent"
        />
        <Mark vendor={row.vendor} />
        <span className="flex min-w-0 flex-1 flex-col">
          <span className="text-fg">{name}</span>
          <span className="truncate text-xs text-muted">
            {!row.installed ? 'Not installed' : ready ? (row.email ?? 'Signed in') : NOTE[row.state]}
          </span>
        </span>
        {ready && <span aria-hidden className="size-2 shrink-0 rounded-full bg-success" />}
        {!row.installed && (
          <InstallButton tool={row.vendor} icon={<Download />}>
            Install
          </InstallButton>
        )}
      </label>
      {!row.installed && (
        <div className="px-3 empty:hidden">
          <Installing tool={row.vendor} />
        </div>
      )}
    </div>
  );
}
