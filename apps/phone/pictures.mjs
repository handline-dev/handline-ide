// Copies the agents' pictures the app draws from the Mac app's folder, the one place they are kept, into assets/people (not in the repo).
import { execFileSync } from 'node:child_process';
import { copyFileSync, cpSync, mkdirSync, rmSync } from 'node:fs';
import { join } from 'node:path';

const town = join(import.meta.dirname, '../web/public/town');
const people = join(import.meta.dirname, 'assets/people');
rmSync(people, { recursive: true, force: true });
mkdirSync(people, { recursive: true });
cpSync(join(town, 'agents/heads'), join(people, 'heads'), { recursive: true });
for (const kind of ['', 'tee', 'shirt', 'hoodie', 'jacket'])
  cpSync(join(town, 'agents/body', kind, 'walk-front.png'), join(people, 'body', kind, 'walk-front.png'));
copyFileSync(join(town, 'founder.png'), join(people, 'founder.png'));

// The look-only Town page, built from the Mac app's sources as one html file the app's web view loads.
execFileSync('pnpm', ['--dir', join(import.meta.dirname, '../web'), 'build:phone'], { stdio: 'inherit' });
mkdirSync(join(import.meta.dirname, 'assets/town'), { recursive: true });
copyFileSync(join(import.meta.dirname, '../web/dist-phone/phone.html'), join(import.meta.dirname, 'assets/town/index.html'));
