// The person's own GitHub in Settings > Accounts: Add account's GitHub choice, and its row once connected.
import { useGithub, useWrite } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { GitHubMark } from '#src/settings/SignInButtons.tsx';
import { openGithubSteps } from '#src/usage/LoginSteps.tsx';

/** Starts the person's GitHub login and opens its page and code in the steps dialog. One left waiting (its dialog went with a closed
 * window) is ended first, as the daemon takes one at a time. */
export function useConnectGithub() {
  const waiting = useGithub().data?.login;
  const connect = useWrite('github.connect');
  const cancel = useWrite('github.connect_cancel');
  const start = async () => {
    try {
      if (waiting?.state === 'waiting') await cancel.mutateAsync({ login_id: waiting.login_id });
      openGithubSteps('Add your GitHub account', await connect.mutateAsync({}));
    } catch {
      // The write has told the refusal.
    }
  };
  return { start, busy: connect.isPending || cancel.isPending };
}

/** A row for each GitHub login of theirs: one connected on several devices is one row. */
export function GithubRows() {
  const me = useMe();
  const mine = new Map((useGithub().data?.connections ?? []).filter((c) => c.person === me).map((c) => [c.login, c]));
  return [...mine.values()].map((c) => (
    <section key={c.login} className="flex items-center gap-3 border-b border-border p-4 pl-11">
      <span className="size-4 shrink-0 text-muted">
        <GitHubMark />
      </span>
      <span className="truncate text-sm text-fg">{c.login}</span>
      {c.name && <span className="truncate text-sm text-muted">{c.name}</span>}
    </section>
  ));
}
