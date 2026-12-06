import { execFileSync, spawnSync } from 'node:child_process';
import { chmodSync, mkdirSync, mkdtempSync, readFileSync, renameSync, rmSync, utimesSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { checkRelease } from './release-policy.mjs';
const root = fileURLToPath(new URL('../', import.meta.url));
const profiles = JSON.parse(readFileSync(new URL('../internal/buildinfo/profiles.json', import.meta.url), 'utf8'));

const [action = 'package', channel = 'dev', ...args] = process.argv.slice(2);
if (!['dev', 'stable'].includes(channel) || !['package', 'run', 'binary', 'cli'].includes(action)) throw Error('Usage: build-channel.mjs package|run|binary|cli dev|stable [arguments]');
const upload = args.some(arg => /^--?upload(?:=(?:1|t|true))?$/i.test(arg));
if (channel === 'dev' && upload) throw Error('Dev builds cannot upload releases');
if (upload) checkRelease();
const githubOAuthClientID = channel === 'stable' ? (process.env.GATEWAY_GITHUB_OAUTH_CLIENT_ID ?? '').trim() : '';
if ((upload || githubOAuthClientID) && !/^[a-zA-Z0-9]+$/.test(githubOAuthClientID)) {
 throw Error('Set GATEWAY_GITHUB_OAUTH_CLIENT_ID to the public GitHub OAuth App client ID');
}
let revision = 'local';
try {
 revision = execFileSync('git', ['rev-parse','--short=8','HEAD'], {cwd:root,encoding:'utf8'}).trim();
 if (execFileSync('git',['status','--porcelain'],{cwd:root,encoding:'utf8'}).trim()) revision += '.dirty';
} catch { /* Source archives have no Git metadata. */ }
const sharedOverview = action === 'package' && channel === 'dev' && process.env.GATEWAY_SHARED_OVERVIEW === '1';
const ldflags = [
 ...(sharedOverview ? ['-X github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/desktop.overviewPackaged=true'] : []),
 `-X github.com/DengNaichen/mcp-gateway/internal/buildinfo.channel=${channel}`,
 `-X github.com/DengNaichen/mcp-gateway/internal/buildinfo.revision=${revision}`,
 ...(githubOAuthClientID ? [`-X github.com/DengNaichen/mcp-gateway/internal/upstream.hostedGitHubOAuthClientID=${githubOAuthClientID}`] : []),
].join(' ');
const env = {...process.env, CGO_ENABLED:'0', GATEWAY_BUILD_CHANNEL:channel, MYGO_LDFLAGS:ldflags};
if (channel === 'dev') { delete env.MYGO_UPDATER_PRIVATE_KEY; delete env.MACOS_SIGNING_IDENTITY; delete env.MACOS_NOTARY_PROFILE; delete env.NOTARY_KEYCHAIN; delete env.WINDOWS_CERTIFICATE_FILE; delete env.MYGO_WINDOWS_CERTIFICATE_PASSWORD; }

function parsePlatforms(cliArgs) {
 for (let i = 0; i < cliArgs.length; i++) {
  if (cliArgs[i] === '-platform' && cliArgs[i + 1]) return cliArgs[i + 1].split(',').map(s => s.trim()).filter(Boolean);
  if (cliArgs[i].startsWith('-platform=')) return cliArgs[i].slice('-platform='.length).split(',').map(s => s.trim()).filter(Boolean);
 }
 const goos = process.platform === 'win32' ? 'windows' : process.platform;
 return [`${goos}/${process.arch === 'x64' ? 'amd64' : process.arch}`];
}

const { slug, cli } = profiles[channel];
const helpers = [['./cmd/gateway-hook', `${slug}-hook`], ['./cmd/mgw', cli]];

function buildBundledHelpers() {
 const targets = parsePlatforms(args);
 const builtDirs = [];
 for (const target of targets) {
  const [goos, goarch] = target.split('/');
  if (!goos || !goarch) continue;
  const dirs = goarch === 'universal' && goos === 'darwin' ? [['darwin', 'arm64'], ['darwin', 'amd64']] : [[goos, goarch]];
  for (const [osName, archName] of dirs) {
   const outDir = path.join(root, 'resources', `${osName}-${archName}`);
   mkdirSync(outDir, { recursive: true });
   const ext = osName === 'windows' ? '.exe' : '';
   for (const [pkg, binName] of helpers) {
    const res = spawnSync('go', ['build', '-ldflags', ldflags, '-o', path.join(outDir, binName + ext), pkg], {
     cwd: root,
     env: { ...env, GOOS: osName, GOARCH: archName },
     stdio: 'inherit',
    });
    if (res.error) throw res.error;
    if (res.status !== 0) process.exit(res.status ?? 1);
   }
   builtDirs.push(outDir);
  }
 }
 return builtDirs;
}

if (action === 'cli') {
 const out = path.join(root, 'build', channel);
 mkdirSync(out, { recursive: true });
 for (const target of parsePlatforms(args)) {
  const [GOOS, GOARCH] = target.split('/');
  const stage = mkdtempSync(path.join(out, '.cli-'));
  try {
   const names = [];
   for (const [pkg, name] of [...helpers, ['./cmd/gateway', `${slug}-server`]]) {
    const bin = path.join(stage, name);
    execFileSync('go', ['build', '-trimpath', '-ldflags', `${ldflags} -s -w`, '-o', bin, pkg],
     { cwd: root, env: { ...env, GOOS, GOARCH }, stdio: 'inherit' });
    chmodSync(bin, 0o755);
    utimesSync(bin, 0, 0);
    names.push(name);
   }
   const archive = `${slug}-cli-${profiles.version}-${GOOS}-${GOARCH}.tar.gz`;
   execFileSync('tar', ['--format=ustar', '--numeric-owner', '--owner=0', '--group=0', '-czf', archive, ...names],
    { cwd: stage, stdio: 'inherit' });
   renameSync(path.join(stage, archive), path.join(out, archive));
  } finally {
   rmSync(stage, { recursive: true, force: true });
  }
 }
 process.exit(0);
}

let command;
if (action === 'package') command=['tool','mygo','build',...args];
else if (action === 'run') command=['run','-ldflags',ldflags,'./cmd/gateway-desktop',...args];
else {
 const ext = (env.GOOS || (process.platform === 'win32' ? 'windows' : process.platform)) === 'windows' ? '.exe' : '';
 command=['build','-ldflags',ldflags,'-o',`bin/${channel}/gateway-desktop${ext}`,...args,'./cmd/gateway-desktop'];
}

let exitCode = 1;
try {
 if (action === 'package') buildBundledHelpers();
 const result=spawnSync('go',command,{cwd:root,env,stdio:'inherit'});
 if(result.error)throw result.error;
 exitCode = result.status ?? 1;
} finally {
 if (action === 'package') rmSync(path.join(root, 'resources'), { recursive: true, force: true });
}
process.exit(exitCode);
