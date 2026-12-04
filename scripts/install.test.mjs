import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import {
  copyFileSync, existsSync, lstatSync, mkdirSync, mkdtempSync, readFileSync,
  readdirSync, readlinkSync, rmSync, statSync, symlinkSync, writeFileSync,
} from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath, pathToFileURL } from 'node:url';

test('Linux release installer', { skip: process.platform !== 'linux' }, async t => {
  const root = fileURLToPath(new URL('../', import.meta.url));
  const { version, stable } = JSON.parse(readFileSync(path.join(root, 'internal/buildinfo/profiles.json')));
  const arch = process.arch === 'x64' ? 'amd64' : process.arch;
  const asset = `mcp-gateway-cli-${version}-linux-${arch}.tar.gz`;
  const scratch = mkdtempSync(path.join(tmpdir(), 'gateway-install-'));
  t.after(() => rmSync(scratch, { recursive: true, force: true }));

  // CI supplies its rendered installer and checksums. A standalone run builds the release.
  const url = process.env.MCP_GATEWAY_DOWNLOAD_URL;
  const release = url ? fileURLToPath(url) : scratch;
  const archive = path.join(release, asset);
  let installer = path.join(release, 'install.sh');
  if (!url) {
    execFileSync(process.execPath, ['scripts/build-channel.mjs', 'cli', 'stable', '-platform', `linux/${arch}`],
      { cwd: root, stdio: 'inherit' });
    copyFileSync(path.join(root, 'build/stable', asset), archive);
    const hash = createHash('sha256').update(readFileSync(archive)).digest('hex');
    writeFileSync(path.join(release, 'SHA256SUMS'), `${hash}  ${asset}\n`);
    installer = path.join(root, 'scripts/install.sh');
  }

  const home = path.join(scratch, 'user home');
  const config = path.join(home, '.config');
  const bin = path.join(home, '.mcp-gateway/bin');
  const binDir = path.join(home, '.local/bin');
  const link = path.join(binDir, stable.cli);
  const shortLink = path.join(binDir, stable.cliAlias);
  const unit = path.join(config, 'systemd/user/mcp-gateway.service');
  const data = path.join(config, 'mcp-gateway');
  const commands = path.join(scratch, 'commands');
  mkdirSync(commands);
  // Keep service operations inside this test even on a developer's logged-in desktop.
  writeFileSync(path.join(commands, 'systemctl'), `#!/bin/sh
echo "$*" >> "$HOME/systemctl.log"
case "$2" in
  show-environment|is-active) test -f "$HOME/active" ;;
  try-restart) test ! -f "$HOME/restart-failed" ;;
esac
`, { mode: 0o755 });
  writeFileSync(path.join(commands, 'loginctl'), '#!/bin/sh\necho no\n', { mode: 0o755 });
  const env = {
    HOME: home, TMPDIR: scratch, PATH: commands + ':' + process.env.PATH, SHELL: '/bin/bash',
    MCP_GATEWAY_DOWNLOAD_URL: pathToFileURL(release).href,
  };
  if (!url) env.MCP_GATEWAY_VERSION = 'v' + version;
  const run = (...args) => execFileSync('sh', [installer, ...args], { env, encoding: 'utf8' });
  const rejects = (options, message) => {
    const result = spawnSync('sh', [installer], { env: { ...env, ...options }, encoding: 'utf8' });
    assert.notEqual(result.status, 0);
    assert.match(result.stderr, message);
  };

  await t.test('checksum mismatch leaves the destination untouched', () => {
    const broken = path.join(scratch, 'broken');
    mkdirSync(broken);
    symlinkSync(archive, path.join(broken, asset));
    writeFileSync(path.join(broken, 'SHA256SUMS'), `${'0'.repeat(64)}  ${asset}\n`);
    rejects({ MCP_GATEWAY_DOWNLOAD_URL: pathToFileURL(broken).href }, /SHA-256 mismatch/);
    assert.equal(existsSync(home), false);
  });

  await t.test('foreign files and dangling links survive install and uninstall', () => {
    mkdirSync(binDir, { recursive: true });
    writeFileSync(link, 'mine');
    rejects({}, /Refusing to overwrite/);
    run('--uninstall');
    assert.equal(readFileSync(link, 'utf8'), 'mine');
    rmSync(link);
    symlinkSync('/some/other/tool', link);
    rejects({}, /Refusing to overwrite/);
    run('--uninstall');
    assert.equal(readlinkSync(link), '/some/other/tool');
    assert.equal(existsSync(bin), false);
    rmSync(link);
  });

  const names = ['gatewayctl', 'mcp-gateway-hook', 'mcp-gateway-server'];
  await t.test('fresh install runs both command names', () => {
    assert.deepEqual(execFileSync('tar', ['-tzf', archive], { encoding: 'utf8' }).trim().split('\n').sort(), names);
    assert.match(run(), /--service/);
    assert.equal(readlinkSync(link), path.join(bin, 'gatewayctl'));
    assert.deepEqual(readdirSync(bin).sort(), names);
    for (const name of names) assert.equal(statSync(path.join(bin, name)).mode & 0o777, 0o755);
    assert.equal(readlinkSync(shortLink), path.join(bin, 'gatewayctl'));
    assert.match(execFileSync(shortLink, ['--help'], { env, encoding: 'utf8' }), /^Usage: mgw /);
    assert.match(execFileSync(link, ['--help'], { env, encoding: 'utf8' }), /^Usage: gatewayctl /);
  });

  await t.test('reinstall replaces old binaries and restarts an active user service', () => {
    const hook = path.join(bin, 'mcp-gateway-hook');
    const original = readFileSync(hook);
    writeFileSync(hook, 'old version');
    rmSync(link);
    symlinkSync(path.join(bin, 'old-cli'), link);
    rmSync(shortLink);
    assert.match(run('--service'), /systemctl --user enable --now mcp-gateway.service/);
    assert.match(readFileSync(unit, 'utf8'), /^ExecStart=%h\/\.mcp-gateway\/bin\/mcp-gateway-server -data %E\/mcp-gateway$/m);
    assert.deepEqual(readFileSync(hook), original);
    assert.equal(readlinkSync(link), path.join(bin, 'gatewayctl'));
    assert.equal(readlinkSync(shortLink), path.join(bin, 'gatewayctl'));
    const offline = spawnSync('sh', [installer], { env, encoding: 'utf8' });
    assert.equal(offline.status, 0);
    assert.match(offline.stderr, /systemd user bus.*try-restart/);
    writeFileSync(path.join(home, 'active'), '');
    run('--service');
    assert.match(readFileSync(path.join(home, 'systemctl.log'), 'utf8'), /--user enable --now mcp-gateway.service/);
    writeFileSync(path.join(home, 'systemctl.log'), '');
    run();
    assert.match(readFileSync(path.join(home, 'systemctl.log'), 'utf8'), /--user try-restart mcp-gateway.service/);
    writeFileSync(path.join(home, 'restart-failed'), '');
    rejects({}, /Binaries upgraded.*try-restart/);
    assert.deepEqual(readdirSync(bin).sort(), names);
  });

  await t.test('uninstall removes the service, binaries and link and preserves user data', () => {
    mkdirSync(data, { recursive: true });
    writeFileSync(path.join(data, 'settings'), 'keep me');
    writeFileSync(path.join(home, 'systemctl.log'), '');
    assert.ok(run('--uninstall').includes(data));
    assert.match(readFileSync(path.join(home, 'systemctl.log'), 'utf8'), /--user disable --now mcp-gateway.service\n--user daemon-reload/);
    assert.equal(existsSync(unit), false);
    assert.deepEqual(readdirSync(bin), []);
    assert.equal(lstatSync(link, { throwIfNoEntry: false }), undefined);
    assert.equal(lstatSync(shortLink, { throwIfNoEntry: false }), undefined);
    assert.equal(readFileSync(path.join(data, 'settings'), 'utf8'), 'keep me');
    run('--uninstall');
  });

  await t.test('short name conflicts preserve the user file and legacy command', () => {
    rmSync(path.join(home, 'active'), { force: true });
    writeFileSync(shortLink, 'mine');
    const result = spawnSync('sh', [installer], { env, encoding: 'utf8' });
    assert.equal(result.status, 0, result.stderr);
    assert.match(result.stderr, /Could not link .*mgw/);
    assert.equal(readlinkSync(link), path.join(bin, 'gatewayctl'));
    run('--uninstall');
    assert.equal(readFileSync(shortLink, 'utf8'), 'mine');
  });
});
