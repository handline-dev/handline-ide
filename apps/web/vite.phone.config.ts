import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig, type Plugin } from 'vite';

/** The phone's Town page as one html file: its script and styles written into it, for a web view that loads a file with nothing beside it. */
function oneFile(): Plugin {
  return {
    name: 'handline-one-file',
    enforce: 'post',
    generateBundle(_, bundle) {
      const page = Object.values(bundle).find((f) => f.type === 'asset' && f.fileName.endsWith('.html'));
      if (!page || page.type !== 'asset') return;
      let html = String(page.source);
      for (const [name, file] of Object.entries(bundle)) {
        if (file.type === 'chunk' && file.isEntry) {
          // A function replacement: the script holds `$` text a string replacement would take for its own.
          html = html
            .replace(/<script[^>]*src="[^"]*"[^>]*><\/script>/, () => '')
            .replace('</body>', () => `<script>${file.code.replace(/<\/script/gi, '<\\/script')}</script></body>`);
          delete bundle[name];
        } else if (file.type === 'asset' && file.fileName.endsWith('.js')) {
          // The page's own worker fallback, which the inline worker replaces.
          delete bundle[name];
        } else if (file.type === 'asset' && file.fileName.endsWith('.css')) {
          html = html
            .replace(/<link[^>]*rel="stylesheet"[^>]*>/, () => '')
            .replace('</head>', () => `<style>${String(file.source)}</style></head>`);
          delete bundle[name];
        }
      }
      page.source = html;
    },
  };
}

/** Every picture of Town's people (public/town) as a data url by its path, for the page to load from itself: a web view that opens a file
 *  would not let a canvas or a texture take the pictures beside it. */
const ASSETS = 'virtual:town-assets';
function townAssets(): Plugin {
  const root = join(import.meta.dirname, 'public');
  const pngs = (dir: string): string[] =>
    readdirSync(dir).flatMap((name) => {
      const path = join(dir, name);
      if (statSync(path).isDirectory()) return pngs(path);
      return name.endsWith('.png') ? [path] : [];
    });
  return {
    name: 'handline-town-assets',
    resolveId: (id) => (id === ASSETS ? `\0${ASSETS}` : undefined),
    load(id) {
      if (id !== `\0${ASSETS}`) return undefined;
      const all = pngs(join(root, 'town')).filter((p) => !p.includes('/town/source/'));
      const entries = all.map((p) => [relative(root, p), `data:image/png;base64,${readFileSync(p).toString('base64')}`]);
      return `export default ${JSON.stringify(Object.fromEntries(entries))};`;
    },
  };
}

/** `vite build -c vite.phone.config.ts`: dist-phone/phone.html. */
export default defineConfig({
  plugins: [react({ babel: { plugins: ['babel-plugin-react-compiler'] } }), tailwindcss(), townAssets(), oneFile()],
  base: './',
  publicDir: false,
  build: {
    outDir: 'dist-phone',
    emptyOutDir: true,
    assetsInlineLimit: Number.MAX_SAFE_INTEGER,
    cssCodeSplit: false,
    modulePreload: false,
    rollupOptions: { input: 'phone.html', output: { format: 'iife', inlineDynamicImports: true } },
  },
  worker: { format: 'iife' },
});
