import { describe, expect, it } from 'vitest';
import { legalPage } from '#src/Legal.tsx';
import { renderLegal, slug } from '#src/legal/render.ts';

describe('legal pages', () => {
  it('matches only the two paths', () => {
    expect(legalPage('/privacy')).toBe('privacy');
    expect(legalPage('/terms/')).toBe('terms');
    expect(legalPage('/join/x')).toBeUndefined();
  });

  it('gives headings ids from their words and table cells their column name', () => {
    expect(slug('Services your app talks to')).toBe('services-your-app-talks-to');
    const html = renderLegal('## 1. What we do\n\n| A | B |\n|---|---|\n| x | y |\n', [[40]]);
    expect(html).toContain('<h2 id="1-what-we-do">');
    expect(html).toContain('<td data-label="B">y</td>');
    expect(html).toContain('<col style="width:40%">');
  });
});
