import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { expect, it, vi } from 'vitest';
import { Section } from '#src/sidebar/Section.tsx';

const draw = ({ folded, onFold }: { folded: boolean; onFold: () => void }) => {
  const el = document.createElement('div');
  act(() =>
    createRoot(el).render(
      <Section title="handline" folded={folded} onFold={onFold}>
        <p>architect</p>
      </Section>,
    ),
  );
  return el;
};

it('a folded workspace shows only its header, and its chevron unfolds it', () => {
  const onFold = vi.fn();
  const folded = draw({ folded: true, onFold });
  expect(folded.textContent).not.toContain('architect');
  act(() => folded.querySelector<HTMLButtonElement>('[aria-label="Unfold handline"]')!.click());
  expect(onFold).toHaveBeenCalledOnce();
  expect(draw({ folded: false, onFold }).textContent).toContain('architect');
});
