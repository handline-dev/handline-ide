import { useState } from 'react';
import { LegalLinks } from '#src/Footer.tsx';
import { ArrowIcon, CopyIcon, DownloadIcon } from '#src/icons.tsx';
import type { Invite } from '#src/invite.ts';
import { useRelease } from '#src/release.ts';

/** Where an invite link opens: who invites, to which cluster and as what, then the two steps in order (get the app, open the invite in
 * it), and the link to paste into the app. */
export function Join({ invite }: { invite: Invite }) {
  const release = useRelease();
  const meta = [invite.role, invite.until && `until ${invite.until}`].filter(Boolean).join(' · ');
  return (
    <main className="join">
      <div className="join-card">
        <img src="/favicon.svg" alt="Handline" width={48} height={48} />
        <h1>
          <span className="join-from">{invite.from ? `${invite.from} invited you to` : 'You are invited to'}</span>{' '}
          <span className="join-cluster">{invite.cluster || 'Handline'}</span>
        </h1>
        {meta && <p className="join-role">{meta}</p>}
        <ol className="join-steps">
          <li>
            <span className="join-n">1</span>
            <span className="join-step">Get Handline for Mac</span>
            <a className="button small" href={release.arm64}>
              <DownloadIcon />
              Download
            </a>
          </li>
          <li>
            <span className="join-n">2</span>
            <span className="join-step">Open this invite in it</span>
            <a className="button small quiet" href={invite.openUrl}>
              <ArrowIcon />
              Open in Handline
            </a>
          </li>
        </ol>
        <CopyLink link={invite.link} />
      </div>
      <nav className="join-links">
        <a href="/">What is Handline?</a>
        <LegalLinks />
      </nav>
    </main>
  );
}

function CopyLink({ link }: { link: string }) {
  const [copied, setCopied] = useState(false);
  const shown = link.replace(/^https?:\/\//, '').split('#')[0];
  const copy = () =>
    void navigator.clipboard.writeText(link).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    });
  return (
    <div className="join-link">
      <code title={link}>{shown}</code>
      <button type="button" className="button small quiet" onClick={copy}>
        <CopyIcon />
        {copied ? 'Copied' : 'Copy'}
      </button>
    </div>
  );
}
