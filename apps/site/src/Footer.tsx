import { sourceUrl } from '#src/release.ts';

export type LegalPage = 'privacy' | 'terms';

const links: { page: LegalPage; label: string }[] = [
  { page: 'privacy', label: 'Privacy' },
  { page: 'terms', label: 'Terms' },
];

/** The two legal links; the page being read is plain text, not a link to itself. */
export function LegalLinks({ current }: { current?: LegalPage }) {
  return links.map(({ page, label }) =>
    page === current ? (
      <span key={page} aria-current="page">
        {label}
      </span>
    ) : (
      <a key={page} href={`/${page}`}>
        {label}
      </a>
    ),
  );
}

export function Footer({ current, note }: { current?: LegalPage; note?: string }) {
  return (
    <footer>
      {note && <span>{note}</span>}
      <nav>
        <LegalLinks current={current} />
        <a href={sourceUrl}>Source</a>
      </nav>
    </footer>
  );
}
