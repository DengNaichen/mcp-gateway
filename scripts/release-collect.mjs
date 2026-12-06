import { createHash } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import { copyFileSync, mkdirSync, readdirSync, readFileSync, statSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { checkRelease } from './release-policy.mjs';

export function isUpdateManifest(name) {
  return name.startsWith('update-') && name.endsWith('.json');
}

export function isChecksumsFile(name) {
  return name === 'SHA256SUMS';
}

export function sha256File(filePath) {
  return createHash('sha256').update(readFileSync(filePath)).digest('hex');
}

/**
 * Flatten downloaded workflow artifact directories into a single release stage directory.
 * Duplicate filenames (e.g. install.ps1 produced by both Windows architectures) must be byte-identical.
 */
export function stageReleaseAssets(inputRoot, stageDir) {
  mkdirSync(stageDir, { recursive: true });
  const staged = new Map();

  function walk(dir) {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
      const fullPath = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        walk(fullPath);
        continue;
      }
      if (!entry.isFile() || isChecksumsFile(entry.name)) {
        continue;
      }
      const hash = sha256File(fullPath);
      if (staged.has(entry.name)) {
        if (staged.get(entry.name).hash !== hash) {
          throw new Error(`Conflicting duplicate release asset ${entry.name}`);
        }
        continue;
      }
      const dest = path.join(stageDir, entry.name);
      copyFileSync(fullPath, dest);
      staged.set(entry.name, { path: dest, hash });
    }
  }

  walk(inputRoot);
  if (staged.size === 0) {
    throw new Error(`No release assets found under ${inputRoot}`);
  }
  return staged;
}

export function parseChecksums(text) {
  const sums = new Map();
  for (const rawLine of text.split(/\r?\n/)) {
    const match = rawLine.match(/^([0-9a-f]{64}) [ *](.+)$/);
    if (match) {
      sums.set(match[2], match[1]);
    }
  }
  return sums;
}

export function formatChecksums(sums) {
  const names = [...sums.keys()].sort((a, b) => (a < b ? -1 : a > b ? 1 : 0));
  return names.map(name => `${sums.get(name)}  ${name}\n`).join('');
}

/**
 * Compute SHA256SUMS for all non-manifest staged files, merging with any existing
 * checksums from an earlier upload to the same draft release.
 */
export function buildMergedChecksums(staged, existingText = '') {
  const sums = parseChecksums(existingText);
  for (const [name, info] of staged.entries()) {
    if (isUpdateManifest(name) || isChecksumsFile(name)) {
      continue;
    }
    sums.set(name, info.hash);
  }
  return formatChecksums(sums);
}

/**
 * Split staged assets into two upload batches matching mygo publish order:
 * 1. Installers, archives, deltas, scripts, and SHA256SUMS.
 * 2. Update manifests (update-*.json) last, so clients never see a manifest before its target archive.
 */
export function planUploadBatches(stageDir) {
  const files = [];
  const manifests = [];
  for (const name of readdirSync(stageDir).sort((a, b) => (a < b ? -1 : a > b ? 1 : 0))) {
    const fullPath = path.join(stageDir, name);
    if (!statSync(fullPath).isFile()) {
      continue;
    }
    if (isUpdateManifest(name)) {
      manifests.push(fullPath);
    } else {
      files.push(fullPath);
    }
  }
  return { files, manifests };
}

function readExistingChecksums(tag, repo) {
  const hasSums = execFileSync(
    'gh',
    ['release', 'view', tag, '--repo', repo, '--json', 'assets', '--jq', 'any(.assets[]; .name == "SHA256SUMS")'],
    { encoding: 'utf8' },
  ).trim();
  if (hasSums !== 'true') {
    return '';
  }
  return execFileSync('gh', ['release', 'download', tag, '--repo', repo, '-p', 'SHA256SUMS', '-O', '-'], {
    encoding: 'utf8',
  });
}

function uploadBatch(tag, repo, paths) {
  if (paths.length === 0) {
    return;
  }
  execFileSync('gh', ['release', 'upload', tag, '--repo', repo, '--clobber', ...paths], { stdio: 'inherit' });
}

function main() {
  const [inputRoot, stageDir] = process.argv.slice(2);
  if (!inputRoot || !stageDir) {
    throw new Error('Usage: node scripts/release-collect.mjs <input-dir> <stage-dir>');
  }
  const { tag, repository } = checkRelease();
  const staged = stageReleaseAssets(inputRoot, stageDir);
  const existing = readExistingChecksums(tag, repository);
  const merged = buildMergedChecksums(staged, existing);
  writeFileSync(path.join(stageDir, 'SHA256SUMS'), merged, 'utf8');

  const { files, manifests } = planUploadBatches(stageDir);
  uploadBatch(tag, repository, files);
  uploadBatch(tag, repository, manifests);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main();
}
