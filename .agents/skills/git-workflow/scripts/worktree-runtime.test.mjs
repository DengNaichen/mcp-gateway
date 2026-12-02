import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {
  BASE_SLOT_API_PORT,
  ENV_FILE,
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
