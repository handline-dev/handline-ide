// Runs `pod install` in ios/, starting from a clone of one shared copy of Pods: a folder of pods costs about 1.4 GB, and on APFS a clone
// shares those blocks, so the second and later worktrees that build the phone cost almost nothing. The copy is kept per set of inputs.
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync, mkdirSync, readFileSync, renameSync, rmSync } from 'node:fs';
import { homedir } from 'node:os';
import { join } from 'node:path';
import process from 'node:process';

const here = import.meta.dirname;
const pods = join(here, 'ios/Pods');
const inputs = [join(here, 'ios/Podfile'), join(here, 'package.json'), join(here, '../../pnpm-lock.yaml')];
const key = createHash('sha256');
for (const file of inputs) key.update(existsSync(file) ? readFileSync(file) : '');
const shared = join(
  process.env.HANDLINE_PODS_CACHE ?? join(homedir(), 'Library/Caches/handline-phone-pods'),
  key.digest('hex').slice(0, 16),
);
const clone = (from, to) => execFileSync('cp', ['-cR', from, to], { stdio: 'inherit' });

if (!existsSync(pods) && existsSync(join(shared, 'Pods'))) clone(join(shared, 'Pods'), pods);
execFileSync('pod', ['install'], { cwd: join(here, 'ios'), stdio: 'inherit' });
if (!existsSync(join(shared, 'Pods'))) {
  mkdirSync(shared, { recursive: true });
  const part = `${shared}/Pods.part`;
  rmSync(part, { recursive: true, force: true });
  clone(pods, part);
  renameSync(part, join(shared, 'Pods'));
}
