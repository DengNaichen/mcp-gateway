import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {
  BASE_SLOT_API_PORT,
  ENV_FILE,
  FRONTEND_DEP_DIRS,
  MARKER,
  MAX_SLOT,
  SECRETS_ENV_FILE,
  SECRETS_MARKER,
  SECRETS_TPL_FILE,
  chooseSlot,
  cleanWorktree,
  formatManagedEnv,
  injectSecrets,
  isManagedSecretsEnv,
  parseManagedEnv,
  setupWorktree,
  slotPorts,
  syncFrontendDeps,
  worktreeIdentity,
} from './worktree-runtime.mjs';

test('worktreeIdentity and slotPorts derive stable non-colliding ports', () => {
  const idA = worktreeIdentity('/tmp/repo/.worktrees/feat-a');
  const idB = worktreeIdentity('/tmp/repo/.worktrees/feat-b');
  assert.match(idA, /^[0-9a-f]{12}$/);
  assert.notEqual(idA, idB);

  const slot = chooseSlot(idA, new Set());
  assert.ok(slot >= 1 && slot <= MAX_SLOT);
  const nextSlot = chooseSlot(idA, new Set([slot]));
  assert.notEqual(nextSlot, slot);
  assert.deepEqual(slotPorts(slot), {
    apiPort: BASE_SLOT_API_PORT + slot,
  });
});

test('chooseSlot fails when all slots are occupied', () => {
  const full = new Set(Array.from({ length: MAX_SLOT }, (_, idx) => idx + 1));
  assert.throws(() => chooseSlot('0123456789ab', full), /no worktree port slot/);
});

test('parseManagedEnv distinguishes managed vs unmanaged files', () => {
  const raw = formatManagedEnv({
    id: 'abcdef012345',
    root: '/tmp/repo/.worktrees/feat-x',
    slot: 4,
  });
  const parsed = parseManagedEnv(raw);
  assert.equal(parsed.managed, true);
  assert.equal(parsed.values.get('GATEWAY_WORKTREE_SLOT'), '4');
  assert.equal(parsed.values.get('GATEWAY_DEV_ADDR'), '127.0.0.1:8804');

  assert.deepEqual(parseManagedEnv('GATEWAY_DEV_ADDR=127.0.0.1:9999\n'), { managed: false });
});

test('setupWorktree and cleanWorktree manage secondary worktrees and protect primary/dirty state', () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'gw-wt-test-'));
  try {
    const primary = path.join(tmp, 'repo');
    fs.mkdirSync(primary);
    const git = (...args) =>
      execFileSync('git', ['-C', primary, ...args], {
        encoding: 'utf8',
        stdio: ['ignore', 'pipe', 'pipe'],
      }).trim();
    git('init', '-b', 'main');
    git('config', 'user.email', 'test@example.com');
    git('config', 'user.name', 'Test User');
    fs.writeFileSync(path.join(primary, '.gitignore'), '/.worktrees/\n.env*\n!.env*.tpl\n');
    fs.writeFileSync(path.join(primary, 'README.md'), '# test\n');
    git('add', '.gitignore', 'README.md');
    git('commit', '-m', 'init');

    const wt1 = path.join(primary, '.worktrees', 'feat-one');
    const wt2 = path.join(primary, '.worktrees', 'feat-two');
    git('worktree', 'add', '-b', 'feat/one', wt1);
    git('worktree', 'add', '-b', 'feat/two', wt2);

    // Primary setup does not create .env.worktree.
    const primaryRes = setupWorktree(primary);
    assert.equal(primaryRes.runtime, null);
    assert.equal(fs.existsSync(path.join(primary, ENV_FILE)), false);

    // Secondary worktrees get distinct slots and managed .env.worktree.
    const res1 = setupWorktree(wt1);
    const res2 = setupWorktree(wt2);
    assert.ok(res1.runtime && res2.runtime);
    assert.notEqual(res1.runtime.slot, res2.runtime.slot);
    assert.ok(fs.readFileSync(path.join(wt1, ENV_FILE), 'utf8').startsWith(`${MARKER}\n`));

    // Rerun preserves slot.
    const res1Again = setupWorktree(wt1);
    assert.equal(res1Again.runtime.slot, res1.runtime.slot);

    // Unmanaged .env.worktree is never overwritten or deleted.
    fs.writeFileSync(path.join(wt2, ENV_FILE), 'CUSTOM=1\n');
    assert.throws(() => setupWorktree(wt2), /not managed/);
    assert.throws(() => cleanWorktree(wt2), /not managed/);

    // Primary checkout cannot be cleaned.
    assert.throws(() => cleanWorktree(primary), /primary checkout/);

    // Dirty secondary worktree refuses cleanup; clean succeeds after reset.
    fs.writeFileSync(path.join(wt1, 'dirty.txt'), 'wip\n');
    assert.throws(() => cleanWorktree(wt1), /uncommitted changes/);
    fs.rmSync(path.join(wt1, 'dirty.txt'));
    const cleanRes = cleanWorktree(wt1);
    assert.equal(cleanRes.cleaned, true);
    assert.equal(fs.existsSync(path.join(wt1, ENV_FILE)), false);
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
});

test('injectSecrets and secondary worktree .env sync integrate cleanly with git worktree remove', () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'gw-wt-secrets-'));
  try {
    const primary = path.join(tmp, 'repo');
    const binDir = path.join(tmp, 'bin');
    fs.mkdirSync(primary);
    fs.mkdirSync(binDir);

    // Stub `op` CLI that resolves op://Dev/tokenhub/api_key deterministically.
    const fakeOp = path.join(binDir, 'fake-op');
    fs.writeFileSync(
      fakeOp,
      [
        '#!/usr/bin/env node',
        'import fs from "node:fs";',
        'const args = process.argv.slice(2);',
        'const idx = args.indexOf("-i");',
        'const raw = fs.readFileSync(args[idx + 1], "utf8");',
        'process.stdout.write(raw.replace("op://Dev/tokenhub-api/api_key", "resolved-test-secret"));',
      ].join('\n'),
      { mode: 0o755 },
    );

    const git = (...args) =>
      execFileSync('git', ['-C', primary, ...args], {
        encoding: 'utf8',
        stdio: ['ignore', 'pipe', 'pipe'],
      }).trim();
    git('init', '-b', 'main');
    git('config', 'user.email', 'test@example.com');
    git('config', 'user.name', 'Test User');
    fs.writeFileSync(path.join(primary, '.gitignore'), '/.worktrees/\n.env*\n!.env*.tpl\n');
    fs.writeFileSync(path.join(primary, SECRETS_TPL_FILE), 'tokenhub_api=op://Dev/tokenhub-api/api_key\n');
    git('add', '.gitignore', SECRETS_TPL_FILE);
    git('commit', '-m', 'init with env template');

    // Inject secrets in primary via stubbed op binary.
    injectSecrets(primary, { opBin: fakeOp });
    const primaryEnv = fs.readFileSync(path.join(primary, SECRETS_ENV_FILE), 'utf8');
    assert.ok(isManagedSecretsEnv(primaryEnv));
    assert.match(primaryEnv, /tokenhub_api=resolved-test-secret/);
    assert.equal(fs.statSync(path.join(primary, SECRETS_ENV_FILE)).mode & 0o777, 0o600);

    // Secondary worktree automatically inherits primary .env without calling op again.
    const wtSync = path.join(primary, '.worktrees', 'feat-sync');
    git('worktree', 'add', '-b', 'feat/sync', wtSync);
    const syncRes = setupWorktree(wtSync);
    assert.equal(syncRes.secrets, 'synced');
    const syncedEnv = fs.readFileSync(path.join(wtSync, SECRETS_ENV_FILE), 'utf8');
    assert.ok(isManagedSecretsEnv(syncedEnv));
    assert.match(syncedEnv, /tokenhub_api=resolved-test-secret/);

    // cleanWorktree removes both .env.worktree and managed .env so `git worktree remove` (no --force) works.
    cleanWorktree(wtSync);
    git('worktree', 'remove', wtSync);
    assert.equal(fs.existsSync(wtSync), false);

    // Unmanaged .env in a worktree is protected against accidental overwrite and cleanup.
    const wtCustom = path.join(primary, '.worktrees', 'feat-custom');
    git('worktree', 'add', '-b', 'feat/custom', wtCustom);
    fs.writeFileSync(path.join(wtCustom, SECRETS_ENV_FILE), 'CUSTOM_SECRET=keep\n');
    setupWorktree(wtCustom);
    assert.equal(fs.readFileSync(path.join(wtCustom, SECRETS_ENV_FILE), 'utf8'), 'CUSTOM_SECRET=keep\n');
    assert.throws(() => injectSecrets(wtCustom, { opBin: fakeOp }), /not managed/);
    assert.throws(() => cleanWorktree(wtCustom), /not managed/);
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
});

test('setupWorktree clones matching frontend node_modules via APFS CoW, strips .vite, and handles mismatches safely', () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'gw-wt-deps-'));
  try {
    const primary = path.join(tmp, 'repo');
    const binDir = path.join(tmp, 'bin');
    fs.mkdirSync(primary);
    fs.mkdirSync(binDir);

    const git = (...args) =>
      execFileSync('git', ['-C', primary, ...args], {
        encoding: 'utf8',
        stdio: ['ignore', 'pipe', 'pipe'],
      }).trim();
    git('init', '-b', 'main');
    git('config', 'user.email', 'test@example.com');
    git('config', 'user.name', 'Test User');
    fs.writeFileSync(path.join(primary, '.gitignore'), '/.worktrees/\n.env*\nnode_modules/\n');

    // Create two tracked frontend packages: prototypes (seeded) and landing (unseeded).
    const protoDir = path.join(primary, 'prototypes');
    const landingDir = path.join(primary, 'landing');
    fs.mkdirSync(protoDir, { recursive: true });
    fs.mkdirSync(landingDir, { recursive: true });
    fs.writeFileSync(path.join(protoDir, 'package.json'), '{"name":"prototypes"}\n');
    fs.writeFileSync(path.join(protoDir, 'package-lock.json'), '{"lockfileVersion":3,"a":1}\n');
    fs.writeFileSync(path.join(landingDir, 'package.json'), '{"name":"landing"}\n');
    fs.writeFileSync(path.join(landingDir, 'package-lock.json'), '{"lockfileVersion":3,"b":1}\n');
    git('add', '.gitignore', 'prototypes', 'landing');
    git('commit', '-m', 'init frontend packages');

    // Seed primary prototypes/node_modules with a real file, a .bin symlink, and a .vite cache.
    const primaryModules = path.join(protoDir, 'node_modules');
    fs.mkdirSync(path.join(primaryModules, 'demo', 'bin'), { recursive: true });
    fs.mkdirSync(path.join(primaryModules, '.bin'), { recursive: true });
    fs.mkdirSync(path.join(primaryModules, '.vite', 'deps'), { recursive: true });
    fs.writeFileSync(path.join(primaryModules, 'demo', 'bin', 'cli.js'), '#!/usr/bin/env node\n', {
      mode: 0o755,
    });
    fs.symlinkSync('../demo/bin/cli.js', path.join(primaryModules, '.bin', 'demo'));
    fs.writeFileSync(path.join(primaryModules, '.vite', 'deps', 'cache.js'), 'cached\n');

    // Use real /bin/cp on macOS, or a portable stub on non-macOS CI so the clone flow is tested everywhere.
    const cpBin =
      process.platform === 'darwin'
        ? '/bin/cp'
        : (() => {
            const fakeCp = path.join(binDir, 'fake-cp');
            fs.writeFileSync(
              fakeCp,
              [
                '#!/usr/bin/env node',
                'import fs from "node:fs";',
                'const [, , flag, src, dst] = process.argv;',
                'if (flag !== "-cR") process.exit(2);',
                'fs.cpSync(src, dst, { recursive: true, verbatimSymlinks: true });',
              ].join('\n'),
              { mode: 0o755 },
            );
            return fakeCp;
          })();

    const wt1 = path.join(primary, '.worktrees', 'feat-deps');
    git('worktree', 'add', '-b', 'feat/deps', wt1);

    // Non-darwin platform skips cloning cleanly.
    const linuxDeps = syncFrontendDeps(primary, wt1, { platform: 'linux', cpBin });
    assert.deepEqual(
      linuxDeps.find((d) => d.dir === 'prototypes'),
      { dir: 'prototypes', status: 'unsupported-platform' },
    );

    // Darwin setup clones prototypes, strips .vite, preserves .bin symlink, and skips unseeded landing.
    const res1 = setupWorktree(wt1, { platform: 'darwin', cpBin });
    assert.ok(FRONTEND_DEP_DIRS.includes('prototypes'));
    assert.deepEqual(
      res1.deps.find((d) => d.dir === 'prototypes'),
      { dir: 'prototypes', status: 'cloned' },
    );
    assert.deepEqual(
      res1.deps.find((d) => d.dir === 'landing'),
      { dir: 'landing', status: 'no-seed' },
    );

    const wt1Modules = path.join(wt1, 'prototypes', 'node_modules');
    assert.equal(fs.lstatSync(path.join(wt1Modules, '.bin', 'demo')).isSymbolicLink(), true);
    assert.equal(fs.readlinkSync(path.join(wt1Modules, '.bin', 'demo')), '../demo/bin/cli.js');
    assert.equal(fs.existsSync(path.join(wt1Modules, '.vite')), false);
    assert.equal(fs.existsSync(path.join(primaryModules, '.vite', 'deps', 'cache.js')), true);

    // Rerun is idempotent and keeps existing node_modules untouched.
    const res1Again = setupWorktree(wt1, { platform: 'darwin', cpBin });
    assert.deepEqual(
      res1Again.deps.find((d) => d.dir === 'prototypes'),
      { dir: 'prototypes', status: 'exists' },
    );

    // Worktree stays git-clean and removes without --force after cleanWorktree.
    cleanWorktree(wt1);
    git('worktree', 'remove', wt1);
    assert.equal(fs.existsSync(wt1), false);

    // Lockfile mismatch skips cloning instead of seeding stale dependencies.
    const wt2 = path.join(primary, '.worktrees', 'feat-mismatch');
    git('worktree', 'add', '-b', 'feat/mismatch', wt2);
    fs.writeFileSync(path.join(wt2, 'prototypes', 'package-lock.json'), '{"lockfileVersion":3,"a":2}\n');
    const res2 = setupWorktree(wt2, { platform: 'darwin', cpBin });
    assert.deepEqual(
      res2.deps.find((d) => d.dir === 'prototypes'),
      { dir: 'prototypes', status: 'lockfile-mismatch' },
    );
    assert.equal(fs.existsSync(path.join(wt2, 'prototypes', 'node_modules')), false);

    // Clone failure cleans up staging dir and does not abort setupWorktree.
    const wt3 = path.join(primary, '.worktrees', 'feat-fail');
    git('worktree', 'add', '-b', 'feat/fail', wt3);
    const failingCp = path.join(binDir, 'fail-cp');
    fs.writeFileSync(failingCp, '#!/bin/sh\nmkdir -p "$3"\nexit 1\n', { mode: 0o755 });
    const res3 = setupWorktree(wt3, { platform: 'darwin', cpBin: failingCp });
    assert.deepEqual(
      res3.deps.find((d) => d.dir === 'prototypes'),
      { dir: 'prototypes', status: 'clone-failed' },
    );
    const leftover = fs
      .readdirSync(path.join(wt3, 'prototypes'))
      .filter((name) => name.startsWith('.node_modules.cow-'));
    assert.deepEqual(leftover, []);
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
});
