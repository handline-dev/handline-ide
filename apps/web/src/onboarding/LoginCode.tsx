// Setup's Claude login: it ends by itself when the browser hands back; when the page shows a code instead, it is pasted here.
import { loginRunning } from '@handline/app-core/usage';
import { useAccounts, useWrite } from '@handline/app-data';
import { Check } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { Input } from '#src/ui/Field.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

export function LoginCode({ account, loginId }: { account: string; loginId: string }) {
  const send = useWrite('account.login_code', account);
  const [code, setCode] = useState('');
  const a = useAccounts().data?.accounts.find((x) => x.name === account);
  if (!a || a.login?.login_id !== loginId || !loginRunning(a)) return null;
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!code.trim()) return;
    send.mutate({ login_id: loginId, code: code.trim() }, { onError: (e) => toastFailed('The code was not taken', e) });
  };
  return (
    <form className="flex items-center gap-2" onSubmit={submit}>
      <Input value={code} onChange={(e) => setCode(e.target.value)} placeholder="Browser code" className="flex-1 font-mono" />
      <Button type="submit" variant="primary" icon={<Check />} disabled={!code.trim() || send.isPending}>
        {send.isPending ? 'Sending…' : 'Submit'}
      </Button>
    </form>
  );
}
