import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { test } from 'node:test';
import { completeScratchRepo } from './devices.mjs';

test('scratch history can be bundled into an empty mirror', () => {
  fs.mkdirSync(path.resolve('.bench'), { recursive: true });
  const root = fs.mkdtempSync(path.resolve('.bench/scratch-history-'));
  const source = process.cwd();
  const seed = path.join(root, 'seed.git');
  const repo = path.join(root, 'clone');
  const mirror = path.join(root, 'mirror.git');
  const env = { HOME: root, PATH: process.env.PATH, GIT_CONFIG_NOSYSTEM: '1', GIT_CONFIG_GLOBAL: '/dev/null' };
  const git = (...args) => execFileSync('git', args, { env, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] }).trim();
  try {
    git('init', '--quiet', '--bare', '--initial-branch=scratch', seed);
    git('-C', seed, 'fetch', '--quiet', '--depth', '1', pathToFileURL(source).href, 'HEAD:refs/heads/scratch');
    git('clone', '--quiet', '--depth', '1', '--single-branch', pathToFileURL(seed).href, repo);
    const tree = git('-C', repo, 'rev-parse', 'HEAD^{tree}');
    // The identity comes from a repository of its own with a made-up one, not from this machine or from GitHub: a CI checkout has neither.
    const identity = path.join(root, 'identity');
    git('init', '--quiet', identity);
    git('-C', identity, 'config', 'user.name', 'Scratch Test');
    git('-C', identity, 'config', 'user.email', 'scratch@example.com');
    completeScratchRepo(repo, identity, env);
    assert.equal(git('-C', repo, 'rev-parse', 'HEAD^{tree}'), tree);
    assert.equal(git('-C', repo, 'rev-list', '--count', 'HEAD'), '1');
    assert.equal(git('-C', repo, 'rev-parse', '--is-shallow-repository'), 'false');
    git('init', '--quiet', '--bare', mirror);
    const bundle = path.join(root, 'work.bundle');
    git('-C', repo, 'bundle', 'create', bundle, 'HEAD');
    git('-C', mirror, 'fetch', '--quiet', bundle, 'HEAD:refs/heads/work');
    assert.equal(git('-C', mirror, 'rev-parse', 'refs/heads/work'), git('-C', repo, 'rev-parse', 'HEAD'));
  } finally { fs.rmSync(root, { recursive: true, force: true }); }
});
