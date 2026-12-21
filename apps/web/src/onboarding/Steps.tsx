// The Connect an AI tool step: a row per tool, with the one thing to do next on it; one connected is enough to go on.
import { Check, Download, ExternalLink, RotateCw } from 'lucide-react';
import { useAccounts } from '@handline/app-data';
import { InstallButton, Installing, useInstall } from '#src/install/install.tsx';
import { useAiTools } from '#src/onboarding/data/progress.ts';
import { leadingVendor, type AiRow } from '#src/onboarding/data/steps.ts';
import { StepView, useStepNav } from '#src/onboarding/StepView.tsx';
import { Mark, vendorOf } from '#src/onboarding/vendors.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { CancelLogin } from '#src/usage/LoginNeed.tsx';
import { useLoginWindow } from '#src/usage/LoginSteps.tsx';

// eslint-disable-next-line handline/copy -- the owner-approved words
const OWN_PLAN = 'Your agents run on your own plan';
const PLANS = [
  { name: 'Claude plans', url: 'https://claude.com/pricing' },
  { name: 'ChatGPT plans', url: 'https://chatgpt.com/pricing' },
];

export function AiStep() {
  const nav = useStepNav();
  const ai = useAiTools();
  const installing = { claude: useInstall('claude').running, codex: useInstall('codex').running };
  const connected = ai.rows.some((r) => r.state === 'ready');
  const leads = leadingVendor(ai.rows, installing);
  return (
    <StepView
      title="Connect an AI tool"
      note={OWN_PLAN}
      primary={{ label: 'Continue', disabled: !connected, next: connected, onClick: nav.next }}
    >
      {ai.loading && <Spinner size={16} className="text-muted" />}
      {ai.rows.map((r) => (
        <ToolRow key={r.vendor} row={r} leads={leads === 'any' || leads === r.vendor} />
      ))}
      {!connected && !ai.loading && (
        <div className="flex flex-col items-center gap-2 pt-2">
          <p className="flex flex-wrap items-center justify-center gap-x-3 text-muted">
            No plan yet?
            {PLANS.map((p) => (
              <a key={p.url} className="inline-flex items-center gap-1 text-accent" href={p.url} target="_blank" rel="noreferrer">
                {p.name}
                <ExternalLink size={12} aria-hidden />
              </a>
            ))}
          </p>
          <Button variant="ghost" onClick={nav.next}>
            Set up later
          </Button>
        </div>
      )}
    </StepView>
  );
}

/** What a row's second line says of its tool. */
function noteOf(r: AiRow): string {
  if (r.state === 'ready') return r.email ?? 'Connected';
  if (r.state === 'logging_in') return 'Finish in your browser';
  return r.state === 'found' && r.adoptable ? 'Signed in on this Mac' : vendorOf(r.vendor).plan;
}

function ToolRow({ row, leads }: { row: AiRow; leads: boolean }) {
  const install = useInstall(row.vendor);
  return (
    <div className="flex items-center gap-3 rounded-md border border-border px-3 py-2.5">
      <Mark vendor={row.vendor} />
      <div className="flex min-w-0 flex-1 flex-col">
        <span className="text-fg">{vendorOf(row.vendor).name}</span>
        {!row.installed && (install.running || install.failed) ? (
          <Installing tool={row.vendor} />
        ) : (
          <span className="truncate text-xs text-muted">{noteOf(row)}</span>
        )}
      </div>
      <RowAction row={row} variant={leads ? 'primary' : 'secondary'} failed={install.failed} />
    </div>
  );
}

function RowAction({ row, variant, failed }: { row: AiRow; variant: 'primary' | 'secondary'; failed: boolean }) {
  const ai = useAiTools();
  const login = useLoginWindow();
  const account = useAccounts().data?.accounts.find((a) => a.name === row.account);
  const { vendor, state, source } = row;
  if (state === 'ready') return <Check size={16} role="img" aria-label="Connected" className="shrink-0 text-success" />;
  if (!row.installed)
    return (
      <InstallButton tool={vendor} variant={variant} icon={failed ? <RotateCw /> : <Download />}>
        {failed ? 'Try again' : 'Install'}
      </InstallButton>
    );
  if (state === 'logging_in') return account ? <CancelLogin account={account} /> : null;
  if (state === 'found' && row.adoptable && source)
    return (
      <Button
        variant={variant}
        icon={null}
        busy={ai.busy}
        onClick={() => void ai.adopt(vendor, source).catch((e: unknown) => toastFailed('Not connected', e))}
      >
        Use this
      </Button>
    );
  return (
    <Button variant={variant} icon={null} busy={login.busy} onClick={() => void login.open({ vendor, account: row.account ?? undefined })}>
      Connect
    </Button>
  );
}
