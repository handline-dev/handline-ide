// What a login shows, whichever tool it is for: the page that opened, then the code to copy there (Codex, GitHub) or the one it gives
// back (Claude). A failed one says why and starts again.
import { Check, Copy, ExternalLink, RotateCw, TriangleAlert } from 'lucide-react';
import type { ComponentProps, FormEvent, ReactNode } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { useCopy } from '#src/ui/copy.ts';
import { Input } from '#src/ui/Field.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import type { Failure } from '#src/ui/FailureCard.tsx';
import { ModalFrame } from '#src/ui/modal.tsx';
import { StepPart } from '#src/ui/StepModal.tsx';

// eslint-disable-next-line handline/copy -- the owner-approved words
const SIGN_IN = 'Sign in on the page that opened';
const PASTE_THERE = 'Paste it on the page that opened';
// eslint-disable-next-line handline/copy -- the owner-approved words
const IF_CODE = 'Does it show a code? Paste it here';

export type ModalSize = ComponentProps<typeof ModalFrame>['size'];

/** The field for the page's code. `handsBack`: the page ends the login by itself, and gives a code only when it cannot. */
type Paste = {
  value: string;
  onChange: (code: string) => void;
  handsBack: boolean;
  label: string;
  icon?: ReactNode;
  /** Sent, until the login ends. */
  busy: boolean;
  send: () => void;
};

type Props = {
  title: string;
  /** Which of several logins it is, "1 of 2". */
  count?: string;
  size?: ModalSize;
  url: string;
  /** The account the page has to be signed in to. */
  who?: string;
  /** The device's name while it is offline: the login waits for it. */
  offline?: string;
  /** What went wrong, in the soft red card above the buttons. */
  failure?: Failure;
  /** Over with no login: only a new one goes on. */
  failed: boolean;
  /** The daemon no longer knows the login: its time ran out or Handline restarted. */
  ended?: boolean;
  again: { busy: boolean; start: () => void };
  close: () => void;
  /** Drawn as a page of a stepped modal, not a window of its own: Back goes to the page before, which ends this login. */
  back?: () => void;
} & ({ code: string; paste?: undefined } | { paste: Paste; code?: undefined });

export function LoginWindow({ title, count, size, url, who, offline, failure, failed, ended, again, close, back, code, paste }: Props) {
  const page = <PageLink url={url} who={who} dead={failed} />;
  const said = (
    <>
      {offline && !failed && (
        <p role="status" className="flex items-center gap-1.5 text-sm text-warning-text">
          <TriangleAlert size={14} className="shrink-0" aria-hidden />
          {offline} is offline
        </p>
      )}
    </>
  );
  const body = paste ? (
    <PasteSteps paste={paste} page={page} said={said} closed={failed || !!offline} failed={failed} />
  ) : (
    <ol className="flex flex-col gap-4">
      <Step n={1} label="Copy this code">
        <ShownCode code={code} dead={failed} />
        {said}
      </Step>
      <Step n={2} label={PASTE_THERE}>
        {page}
      </Step>
    </ol>
  );
  const waiting = (
    <span role="status" className={`${back ? 'ml-auto' : 'mr-auto'} flex min-w-0 items-center gap-2 text-sm text-muted`}>
      <Spinner className="shrink-0" />
      Waiting for your browser
    </span>
  );
  const retry = (
    <Button variant="primary" icon={<RotateCw />} busy={again.busy} onClick={again.start}>
      {ended ? 'Start again' : paste ? 'Try again' : 'Get a new code'}
    </Button>
  );
  const send = paste && (
    <Button
      variant="primary"
      icon={paste.icon ?? <Check />}
      disabled={!paste.value.trim() || !!offline}
      busy={paste.busy}
      onClick={paste.send}
    >
      {paste.label}
    </Button>
  );
  const showWaiting = !paste || paste.handsBack;
  if (back)
    return (
      <StepPart
        error={failure}
        footer={
          <>
            <Button onClick={back}>Back</Button>
            {failed ? <span className="ml-auto">{retry}</span> : showWaiting ? waiting : <span className="ml-auto" />}
            {!failed && send}
          </>
        }
      >
        {body}
      </StepPart>
    );
  return (
    <ModalFrame
      title={
        count ? (
          <span className="flex items-baseline gap-3">
            <span className="min-w-0 flex-1">{title}</span>
            <span className="shrink-0 text-sm font-normal text-muted tabular-nums">{count}</span>
          </span>
        ) : (
          title
        )
      }
      size={size}
      error={failure}
      footer={
        failed ? (
          <>
            <Button onClick={close}>Close</Button>
            {retry}
          </>
        ) : (
          <>
            {showWaiting && waiting}
            <Button onClick={close}>Cancel</Button>
            {send}
          </>
        )
      }
    >
      {body}
    </ModalFrame>
  );
}

function PasteSteps(p: { paste: Paste; page: ReactNode; said: ReactNode; closed: boolean; failed: boolean }) {
  const { paste, page, said, closed, failed } = p;
  const words = paste.handsBack ? IF_CODE : 'Paste the code from the page';
  const submit = (e: FormEvent) => {
    e.preventDefault();
    paste.send();
  };
  const field = (
    <form className="flex flex-col gap-2" onSubmit={submit}>
      <Input
        autoFocus={!paste.handsBack}
        aria-label="Code"
        aria-invalid={failed || undefined}
        autoComplete="off"
        className={failed && paste.value ? 'border-danger!' : ''}
        value={paste.value}
        disabled={paste.busy || closed}
        onChange={(e) => paste.onChange(e.target.value)}
      />
      {said}
    </form>
  );
  const signIn = <Step label={SIGN_IN}>{page}</Step>;
  // One thing to do needs no number, and the code under it must not read as a second one.
  if (paste.handsBack)
    return (
      <div className="flex flex-col gap-4">
        {signIn}
        <div className="flex flex-col gap-2 border-t border-border pt-4">
          <span className="text-sm text-muted">{words}</span>
          {field}
        </div>
      </div>
    );
  return (
    <ol className="flex flex-col gap-4">
      <Step n={1} label={SIGN_IN}>
        {page}
      </Step>
      <Step n={2} label={words}>
        {field}
      </Step>
    </ol>
  );
}

/** `dead`: its login is over, so opening it again leads nowhere. */
function PageLink({ url, who, dead }: { url: string; who?: string; dead: boolean }) {
  return (
    <div className="flex flex-wrap items-center gap-x-3 text-sm">
      {!dead && (
        <a className="inline-flex items-center gap-1.5 text-accent" href={url} target="_blank" rel="noreferrer">
          <ExternalLink size={14} />
          Open it again
        </a>
      )}
      <span className="text-muted">{new URL(url).host}</span>
      {who && <span className="min-w-0 wrap-anywhere text-muted">{who}</span>}
    </div>
  );
}

function ShownCode({ code, dead }: { code: string; dead: boolean }) {
  const { copied, copy } = useCopy();
  return (
    <div className="flex min-h-7 items-center gap-3">
      <output className={`font-mono text-lg font-semibold tracking-widest ${dead ? 'text-muted line-through' : 'text-fg select-all'}`}>
        {code}
      </output>
      {!dead && (
        <Button icon={copied ? <Check className="text-success" /> : <Copy />} onClick={() => copy(code, 'the code')}>
          {copied ? 'Copied' : 'Copy'}
        </Button>
      )}
    </div>
  );
}

function Step({ n, label, children }: { n?: number; label: string; children: ReactNode }) {
  const body = (
    <div className="flex min-w-0 flex-1 flex-col gap-2">
      <span className="text-sm text-fg">{label}</span>
      {children}
    </div>
  );
  if (!n) return body;
  return (
    <li className="flex gap-3">
      <span className="flex size-6 shrink-0 items-center justify-center rounded-full border border-border text-xs text-muted">{n}</span>
      {body}
    </li>
  );
}
