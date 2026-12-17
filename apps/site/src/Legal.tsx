import { useEffect } from 'react';
import { Footer, type LegalPage } from '#src/Footer.tsx';
import { renderLegal } from '#src/legal/render.ts';
import privacy from '#src/legal/privacy.md?raw';
import terms from '#src/legal/terms.md?raw';

const pages: Record<LegalPage, { title: string; text: string; widths: number[][] }> = {
  privacy: {
    title: 'Privacy',
    text: privacy,
    widths: [
      [38, 27],
      [24, 42],
    ],
  },
  terms: { title: 'Terms', text: terms, widths: [] },
};

export function legalPage(path: string): LegalPage | undefined {
  const name = path.replace(/\/+$/, '').slice(1);
  return name === 'privacy' || name === 'terms' ? name : undefined;
}

/** A page of legal text in the site's reading column. The text is a Markdown file kept apart from this layout. */
export function Legal({ page }: { page: LegalPage }) {
  const { title, text, widths } = pages[page];
  const html = renderLegal(text, widths);

  useEffect(() => {
    document.title = `${title} - Handline`;
    const id = decodeURIComponent(window.location.hash.slice(1));
    if (id) document.getElementById(id)?.scrollIntoView();
  }, [title]);

  return (
    <main className="legal">
      <a className="brand" href="/">
        <span aria-hidden>←</span>
        Handline
      </a>
      {/* The HTML comes only from the site's own Markdown files, never from a visitor. */}
      <article dangerouslySetInnerHTML={{ __html: html }} />
      <Footer current={page} />
    </main>
  );
}
