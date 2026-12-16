// Copies the agents' pictures the app draws from the Mac app's folder, the one place they are kept, into assets/people (not in the repo).
import { cpSync, mkdirSync, rmSync } from 'node:fs';
import { join } from 'node:path';

const town = join(import.meta.dirname, '../web/public/town');
const people = join(import.meta.dirname, 'assets/people');
rmSync(people, { recursive: true, force: true });
mkdirSync(people, { recursive: true });
cpSync(join(town, 'agents/heads'), join(people, 'heads'), { recursive: true });
for (const kind of ['', 'tee', 'shirt', 'hoodie', 'jacket'])
  cpSync(join(town, 'agents/body', kind, 'walk-front.png'), join(people, 'body', kind, 'walk-front.png'));
