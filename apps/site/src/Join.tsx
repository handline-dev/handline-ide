import { Download } from '#src/Download.tsx';
import { LegalLinks } from '#src/Footer.tsx';
import { ArrowIcon } from '#src/icons.tsx';
import type { Invite } from '#src/invite.ts';

/** Where an invite link opens: who invites, to which cluster and as what, and the way into the app. */
export function Join({ invite }: { invite: Invite }) {
  return (
    <main className="join">
      <div className="join-card">
        <img src="/favicon.svg" alt="Handline" width={48} height={48} />
        <h1>
          <span className="join-from">{invite.from ? `${invite.from} invited you to` : 'You are invited to'}</span>{' '}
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
      </div>
      <nav className="join-links">
        <LegalLinks />
      </nav>
    </main>
  );
}
