// Add person: the sign-in when this master is not signed in yet and the owner's own name, each the first time only; then the role, then
// the invite link to send.
import { useKept } from '@handline/app-react';
import type { Person } from '@handline/client';
import { ArrowRight, Check, Copy, Link2, ShieldCheck, User } from 'lucide-react';
import { useEffect, useState, type SubmitEvent } from 'react';
import { Button, useAction } from '#src/ui/Button.tsx';
import { ChoiceList } from '#src/ui/ChoiceList.tsx';
import { Field, Input } from '#src/ui/Field.tsx';
import { openModal } from '#src/ui/modal.tsx';
import { StepModal, StepPart } from '#src/ui/StepModal.tsx';
import { toast } from '#src/ui/toast.tsx';
import { useCopy } from '#src/ui/copy.ts';
import { useFirstInvite } from '#src/settings/FirstInvite.tsx';
import { useMasterSignIn } from '#src/settings/data/signIn.ts';
import { SignInButtons } from '#src/settings/SignInButtons.tsx';
import { PersonPreview } from '#src/settings/PersonFace.tsx';
import { handlePreview } from '@handline/app-core/devices';
import { usePeopleWrites } from '#src/settings/data/people.ts';

const ROLES = [
  { value: 'member' as const, label: 'Member', icon: <User />, detail: 'Chats, tasks, own AI accounts, workspaces and agents' }, // copy-ok: the approved join design's words,
  { value: 'owner' as const, label: 'Owner', icon: <ShieldCheck />, detail: 'Also people, accounts and settings' },
];

function NameStep({ next }: { next: () => void }) {
  const [name, setName] = useKept('add-person:name', '');
  const w = usePeopleWrites();
  const call = useAction();
  const typed = name.trim();
  const save = () => void call.go(() => w.rename(typed)).then((ok) => ok && next());
  const submit = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (typed) save();
  };
  return (
    <StepPart
      footer={
        <>
          <span className="flex-1" />
          <Button variant="primary" icon={<ArrowRight />} iconEnd busy={call.busy} disabled={!typed} onClick={save}>
            Next
          </Button>
        </>
      }
    >
      <form className="flex flex-col gap-3" onSubmit={submit}>
        <Field label="Your name">
          <Input autoFocus value={name} maxLength={64} onChange={(e) => setName(e.target.value)} />
        </Field>
        {typed && <PersonPreview name={typed} handle={handlePreview(typed)} />}
      </form>
    </StepPart>
  );
}

function RoleStep({ made }: { made: (link: string) => void }) {
  const [role, setRole] = useKept<Person['role']>('add-person:role', 'member');
  const w = usePeopleWrites();
  const call = useAction();
  const first = useFirstInvite();
  const create = () =>
    first
      .apply()
      .then(() => w.invite(role))
      .then((r) => made(r.link));
  return (
    <StepPart
      footer={
        <>
          <span className="flex-1" />
          <Button variant="primary" icon={<Link2 />} busy={call.busy} onClick={() => void call.go(create)}>
            Create link
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <ChoiceList label="Role" rows={ROLES} value={role} onPick={setRole} />
        {first.words}
      </div>
    </StepPart>
  );
}

function LinkStep({ link, close }: { link: string; close: () => void }) {
  const { copied, copy } = useCopy();
  return (
    <StepPart
      footer={
        <>
          <span className="flex-1" />
          <Button variant="primary" icon={<Check />} onClick={close}>
            Done
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <div className="flex gap-2">
          <Input readOnly value={link} onFocus={(e) => e.currentTarget.select()} />
          <Button icon={copied ? <Check /> : <Copy />} onClick={() => copy(link, 'Invite link')}>
            Copy
          </Button>
        </div>
        <span className="text-xs text-muted">Expires in 7 days · one person</span>
      </div>
    </StepPart>
  );
}

function Sheet({ named, close }: { named: boolean; close: () => void }) {
  const signin = useMasterSignIn();
  const [hasName, setHasName] = useState(named);
  const [link, setLink] = useState<string | null>(null);
  useEffect(() => {
    if (signin.error) toast(signin.error, { tone: 'warning' });
  }, [signin.error]);
  const signInBody =
    signin.state === 'checking' ? null : (
      <div className="flex flex-col gap-3">
        {!signin.code && (
          <span className="flex items-center gap-1.5 text-xs text-muted">
            <Link2 size={12} />
            {'So the link works on any Mac' /* copy-ok: the approved join design's words */}
          </span>
        )}
        <SignInButtons
          code={signin.code}
          url={signin.url}
          signIn={(p) => void signin.signIn(p)}
          waiting={signin.waiting}
          onCancel={() => void signin.cancel()}
        />
      </div>
    );
  const step = signin.state !== 'in' ? 0 : !hasName ? 1 : link ? 3 : 2;
  return (
    <StepModal
      title="Add person"
      size="md"
      onClose={close}
      step={step}
      steps={[
        { body: signInBody },
        { body: <NameStep next={() => setHasName(true)} />, own: true },
        { body: <RoleStep made={setLink} />, own: true },
        { body: link && <LinkStep link={link} close={close} />, own: true },
      ]}
    />
  );
}

export const openAddPerson = ({ named }: { named: boolean }) => openModal<void>((close) => <Sheet named={named} close={() => close()} />);
