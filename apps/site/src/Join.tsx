import { Download } from '#src/Download.tsx';
import { ArrowIcon } from '#src/icons.tsx';
import type { Invite } from '#src/invite.ts';

/** Where an invite link opens: who invites, to which cluster and as what, and the way into the app. */
export function Join({ invite }: { invite: Invite }) {
  return (
    <main className="join">
      <img src="/favicon.svg" alt="Handline" width={48} height={48} />
      <h1>
        {invite.from ? `${invite.from} invited you` : 'You are invited'} to{' '}
        <span className="join-cluster">{invite.cluster || 'Handline'}</span>
      </h1>
      {invite.role && <p className="join-role">{invite.role}</p>}
      <div className="join-actions">
        <a className="button" href={invite.openUrl}>
          Open Handline
          <ArrowIcon />
        </a>
        <Download look="secondary" />
      </div>
    </main>
  );
}
