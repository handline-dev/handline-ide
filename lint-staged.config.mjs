// The pre-commit hook's format and lint (tools/githooks/pre-commit): the files tools/check.sh's prettier and quick lint read,
// so a commit already passes them. Prettier writes first, then each package's eslint reads with its own config.
import { existsSync } from 'node:fs';
import path from 'node:path';

const pretty = /^((packages|apps|web)\/.*\.(ts|tsx|js|mjs|json|css)|[^/]*\.json)$/;
const linted = /^(apps|packages)\/[^/]+\/.*\.(ts|tsx|js|mjs)$/;
const quote = (f) => JSON.stringify(f);

export default (files) => {
  const rel = files.map((f) => ({ abs: f, rel: path.relative(process.cwd(), f).split(path.sep).join('/') }));
  const commands = [];
  const formatted = rel.filter((f) => pretty.test(f.rel)).map((f) => quote(f.abs));
  if (formatted.length) commands.push(`prettier --write ${formatted.join(' ')}`);
  const byPackage = new Map();
  for (const f of rel.filter((f) => linted.test(f.rel))) {
    const dir = f.rel.split('/').slice(0, 2).join('/');
    if (!existsSync(`${dir}/eslint.config.js`) && !existsSync(`${dir}/eslint.config.mjs`)) continue;
    byPackage.set(dir, [...(byPackage.get(dir) ?? []), quote(f.abs)]);
  }
  for (const [dir, list] of byPackage) commands.push(`pnpm --dir ${dir} exec eslint ${list.join(' ')}`);
  return commands;
};
