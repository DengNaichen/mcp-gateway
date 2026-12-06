import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import {
  buildMergedChecksums,
  formatChecksums,
  parseChecksums,
  planUploadBatches,
  sha256File,
  stageReleaseAssets,
} from './release-collect.mjs';

test('stageReleaseAssets flattens parallel platform dirs, deduplicates identical scripts, and ignores per-job SHA256SUMS', () => {
  const work = mkdtempSync(path.join(tmpdir(), 'release-collect-'));
  try {
    const input = path.join(work, 'in');
    const stage = path.join(work, 'stage');
    mkdirSync(path.join(input, 'macos-arm64'), { recursive: true });
    mkdirSync(path.join(input, 'macos-amd64'), { recursive: true });
    mkdirSync(path.join(input, 'windows-amd64'), { recursive: true });
    mkdirSync(path.join(input, 'windows-arm64'), { recursive: true });
    mkdirSync(path.join(input, 'linux'), { recursive: true });

    writeFileSync(path.join(input, 'macos-arm64', 'mcp-gateway-0.3.18-arm64.dmg'), 'arm64-dmg');
    writeFileSync(path.join(input, 'macos-arm64', 'update-darwin-arm64.json'), '{"version":"0.3.18"}');
    writeFileSync(path.join(input, 'macos-arm64', 'SHA256SUMS'), 'stale');
    writeFileSync(path.join(input, 'macos-amd64', 'mcp-gateway-0.3.18-amd64.dmg'), 'amd64-dmg');
    writeFileSync(path.join(input, 'macos-amd64', 'update-darwin-amd64.json'), '{"version":"0.3.18"}');
    writeFileSync(path.join(input, 'windows-amd64', 'install.ps1'), 'same-ps1');
    writeFileSync(path.join(input, 'windows-arm64', 'install.ps1'), 'same-ps1');
    writeFileSync(path.join(input, 'linux', 'install.sh'), 'linux-sh');

    const staged = stageReleaseAssets(input, stage);
    assert.deepEqual([...staged.keys()].sort(), [
      'install.ps1',
      'install.sh',
      'mcp-gateway-0.3.18-amd64.dmg',
      'mcp-gateway-0.3.18-arm64.dmg',
      'update-darwin-amd64.json',
      'update-darwin-arm64.json',
    ]);

    const existing = `${'a'.repeat(64)}  previous-platform.tar.gz\n${'b'.repeat(64)}  install.sh\n`;
    const merged = buildMergedChecksums(staged, existing);
    const parsed = parseChecksums(merged);
    assert.equal(parsed.get('previous-platform.tar.gz'), 'a'.repeat(64));
    assert.equal(parsed.get('install.sh'), sha256File(path.join(stage, 'install.sh')));
    assert.equal(parsed.get('install.ps1'), sha256File(path.join(stage, 'install.ps1')));
    assert.equal(parsed.has('update-darwin-arm64.json'), false);
    assert.equal(parsed.has('update-darwin-amd64.json'), false);

    writeFileSync(path.join(stage, 'SHA256SUMS'), merged);
    const { files, manifests } = planUploadBatches(stage);
    assert.deepEqual(files.map(p => path.basename(p)), [
      'SHA256SUMS',
      'install.ps1',
      'install.sh',
      'mcp-gateway-0.3.18-amd64.dmg',
      'mcp-gateway-0.3.18-arm64.dmg',
    ]);
    assert.deepEqual(manifests.map(p => path.basename(p)), [
      'update-darwin-amd64.json',
      'update-darwin-arm64.json',
    ]);
    assert.equal(readFileSync(path.join(stage, 'SHA256SUMS'), 'utf8'), formatChecksums(parsed));
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
});

test('stageReleaseAssets rejects conflicting duplicate filenames across architectures', () => {
  const work = mkdtempSync(path.join(tmpdir(), 'release-collect-conflict-'));
  try {
    const input = path.join(work, 'in');
    const stage = path.join(work, 'stage');
    mkdirSync(path.join(input, 'windows-amd64'), { recursive: true });
    mkdirSync(path.join(input, 'windows-arm64'), { recursive: true });
    writeFileSync(path.join(input, 'windows-amd64', 'install.ps1'), 'amd64-version');
    writeFileSync(path.join(input, 'windows-arm64', 'install.ps1'), 'arm64-version');

    assert.throws(() => stageReleaseAssets(input, stage), /Conflicting duplicate release asset install\.ps1/);
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
});
