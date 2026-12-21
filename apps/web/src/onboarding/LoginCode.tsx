// Setup's Claude login: it ends by itself when the browser hands back; when the page shows a code instead, it is pasted here.
import { useKept } from '@handline/app-react';
import { loginRunning } from '@handline/app-core/usage';
import { useAccounts, useWrite } from '@handline/app-data';
import { Check } from 'lucide-react';
import { type FormEvent } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { Input } from '#src/ui/Field.tsx';

export function LoginCode({ account, loginId }: { account: string; loginId: string }) {
  const send = useWrite('account.login_code', account);
  const [code, setCode] = useKept(`onboarding:code:${loginId}`, '');
  const a = useAccounts().data?.accounts.find((x) => x.name === account);
  if (!a || a.login?.login_id !== loginId || !loginRunning(a)) return null;
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!code.trim() || send.isPending) return;
    send.mutate({ login_id: loginId, code: code.trim() });
  };
  return (
    <form className="flex items-center gap-2" onSubmit={submit}>
      <Input value={code} onChange={(e) => setCode(e.target.value)} placeholder="Browser code" className="flex-1 font-mono" />
      <Button type="submit" variant="primary" icon={<Check />} disabled={!code.trim()} busy={send.isPending}>
        Submit
      </Button>
    </form>
  );
}
