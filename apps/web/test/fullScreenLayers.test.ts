import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { expect, test } from 'vitest';

const files = (dir: string): string[] =>
  readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
    e.isDirectory() ? files(join(dir, e.name)) : e.name.endsWith('.tsx') ? [join(dir, e.name)] : [],
  );

// A full-screen layer (fixed over the window, or portalled onto the page's body; a portal into a slot on the page is not one) must say
// whether it moves the window (ui/layers.tsx), or the page's drag strips under it take its top buttons. The shared scrim is drawn only
// inside a dialog, so the dialog that renders it declares the layer.
test('every full-screen layer declares itself with useLayer', () => {
  const src = join(import.meta.dirname, '../src');
  const missing = files(src).filter((f) => {
    const text = readFileSync(f, 'utf8');
    if (f.endsWith(join('ui', 'Scrim.tsx'))) return false;
    return /\bfixed inset-0\b|<Scrim\b|createPortal\([\s\S]*document\.body/.test(text) && !text.includes('useLayer(');
  });
  expect(missing.map((f) => f.slice(src.length + 1))).toEqual([]);
});
