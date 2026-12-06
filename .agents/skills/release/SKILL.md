---
name: release
description: "管理 mcp-gateway 的版本升级、tag 打标、GitHub Actions 正式发布与 macOS 本地签名公证打包。当用户要求发版、升级版本号、打 release tag、本地打包签名/公证/上传 Stable 版本或排查 release 流水线时使用。"
---

# Release

本 skill 拥有 `mcp-gateway` 的版本升级、tag 发布与 macOS Stable 本地签名公证流程。

## 共同版本源与发布规则

- **共同版本与渠道定义**：[profiles.json](../../../internal/buildinfo/profiles.json) 定义 `version`、`pluginVersion`、`stable`（`MCP Gateway` / `NaichengDeng.mcp-gateway` / 端口 `8788`）与 `dev`（`MCP Gateway Dev` / `NaichengDeng.mcp-gateway.dev` / 端口 `8789`），由 [mygo.config.ts](../../../mygo.config.ts) 与 `internal/buildinfo` 共用。渠道隔离矩阵见 [architecture.md](../../../docs/design/architecture.md)。
- **构建入口**：受控打包统一通过 [build-channel.mjs](../../../scripts/build-channel.mjs) 注入 `-ldflags` 固定编译期渠道与 Git revision；运行时设置 `GATEWAY_BUILD_CHANNEL` 不会改变应用身份。普通 `make dev` / `make package` 始终为 Dev 渠道且不含更新源、剥离签名与更新私钥环境变量。
- **发布策略保护**（[release-policy.mjs](../../../scripts/release-policy.mjs)）：
  1. 版本号必须符合语义化版本（`X.Y.Z` 或 `X.Y.Z-prerelease`），且工作区干净。
  2. 当前 `HEAD` 必须严格指向 `refs/tags/v<version>`。
  3. GitHub 上 `v<version>` 必须不存在或仍为 `draft`；**已正式发布的版本禁止覆盖上传，必须升版**。无法查询 GitHub 状态时失败中止。
- **凭据与敏感产物**：`.env.release`、`*.p12`、`*.cer`、`*.pem`、`*.key`、`mygo-update.key`、`*.dmg`、`build/` 均已忽略，严禁提交到仓库。
- **默认升版策略**：除非用户明确要求升级大版本（`minor` / `major`），发版一律默认按 `patch` 末位 +1（例如 `0.3.2` -> `0.3.3`），无需额外猜测。
- **纯升版 PR 免二次手动合并**：用户明确要求发版后，若仓库规则要求经 PR 合入 `main`（`main-pull-request` / `main-ci`），该发版授权涵盖纯版本号 bump PR 的创建、等待 CI 变绿后自动以 squash 方式合并、用 `finish-branch` 同步 `main` 并立即运行 `bump-version.sh <version>` 推送 `v<version>` tag，无需停下来让用户手动点合并（普通业务 PR 仍遵循 `git-workflow` 的开 PR 与合并两次授权）。
- **执行确认**：推送 `v<version>` tag 或本地 `--upload` 会影响远端发布状态；仅在目标版本号不明确或用户尚未授权发版时确认。

## 发版前检查

1. 确认当前处于干净的主 checkout `main` 分支并与 `origin/main` 同步：

```sh
git status --short --branch
git fetch --no-tags origin +refs/heads/main:refs/remotes/origin/main
git rev-parse HEAD origin/main
```

2. 查看当前版本、已有 tag，并查询 `DengNaichen/mcp-gateway` 的 GitHub Release 状态（确认目标版本尚未发布或仍为 draft）：

```sh
cat internal/buildinfo/profiles.json
git tag --sort=-v:refname | head -n 10
```

3. 运行回归验证（对齐 CI）：

```sh
CGO_ENABLED=0 go test -count=1 ./...
CGO_ENABLED=0 go test -ldflags='-X github.com/DengNaichen/mcp-gateway/internal/buildinfo.channel=stable' ./...
shellcheck scripts/install.sh
node --test scripts/release-policy.test.mjs scripts/install.test.mjs
python3 scripts/check-doc-links.py
python3 scripts/check-foundation.py
```

## 常规发版（Tag + GitHub Actions）

### 1. 升级版本号并推送 Tag

从干净、同步的 `main` 运行 [bump-version.sh](scripts/bump-version.sh)：

```sh
.agents/skills/release/scripts/bump-version.sh <version>
```

脚本按顺序执行以下校验与动作：
- 校验 `<version>` 符合 SemVer，当前在 `main` 分支，工作区干净且 `HEAD == origin/main`，本地与 `origin` 均不存在 `v<version>` tag。
- 若 [profiles.json](../../../internal/buildinfo/profiles.json) 当前版本不等于 `<version>`，会更新 `version` 字段、提交 `chore: bump version to <version>` 并推送到 `origin/main`（若仓库开启分支保护禁止直推 `main`，可先通过 PR 合并版本号修改到 `main`，再在 `main` 上执行同一命令：当 `profiles.json` 已是 `<version>` 时脚本会跳过修改并直接为 `HEAD` 打标）。
- 创建 `v<version>` tag 并推送到 `origin`。

### 2. 监控 GitHub Release 流水线

Tag 推送触发 [.github/workflows/release.yml](../../../.github/workflows/release.yml)（仓库内串行执行，不取消进行中的发布），跟进该工作流运行状态直至发布完成。

流水线按以下 job 并行构建和发布：
1. `draft-release`（`ubuntu-latest`）：核对 tag 与 `profiles.json` 版本一致、校验 macOS 目标架构列表，运行 `node scripts/release-policy.mjs`，创建 Draft Release（版本号含 `-` 时自动加 `--prerelease`）。
2. `build`（`macos-latest`，按 `darwin/arm64`、`darwin/amd64` 拆为并行 matrix）：校验 `internal/buildinfo`；若配置全部签名/公证 Secrets（`MACOS_CERTIFICATE`、`MACOS_CERTIFICATE_PASSWORD`、`MACOS_SIGNING_IDENTITY`、`APPLE_ID`、`APPLE_TEAM_ID`、`APPLE_APP_PASSWORD`）则导入临时 keychain 签名与公证，否则回退为 ad-hoc 未签名构建并保持 Draft；配置 `MYGO_UPDATER_PRIVATE_KEY` 时生成更新归档、Ed25519 清单与增量包，并在临时 HOME 中对当前架构本地归档实际运行安装脚本验证应用替换、CLI、Hook 和卸载，最后上传工作流产物交由 `collect` 汇总。
3. `linux-cli`（`ubuntu-latest`，与 macOS/Windows 并行）：构建 amd64 和 arm64 的 Linux CLI 归档，渲染统一的 `install.sh`，并在本地归档上验证安装、升级与卸载。
4. `windows-desktop`（`windows-latest`，按 `amd64`、`arm64` 拆为并行 matrix）：构建 Windows NSIS 安装器，验证 PE 架构，并在 `amd64` job 上验证安装、重复安装、CLI 和卸载。配置了 `WINDOWS_CERTIFICATE`（Base64 编码的 PFX）、所需的 `WINDOWS_CERTIFICATE_PASSWORD` 和 `MYGO_UPDATER_PRIVATE_KEY` 时，验证 Authenticode 后交付安装器、更新清单和归档。缺少证书或更新密钥时仅保留未签名的工作流产物。
5. `collect`（`ubuntu-latest`）：汇总 macOS、Linux 与已签名的 Windows 工作流产物，通过 [release-collect.mjs](../../../scripts/release-collect.mjs) 校验跨架构共享脚本一致性、合并 `SHA256SUMS`，并按“安装包/归档/校验和优先、`update-*.json` 清单在后”的顺序一次性上传到 Draft Release。
6. `publish` 在 tag 推送、macOS 已签名、产物汇总上传成功后正式发布。

若需对已存在的未发布 tag 手动补跑构建，可在 GitHub Actions 触发 `workflow_dispatch`（传入 `git_ref` 与可选 `platform`）；`workflow_dispatch` 不会自动运行 `publish`，构建完成后仍为 Draft，需人工核对产物后再发布。

## 本地签名、公证与打包调试

运行 [release-macos-local.sh](scripts/release-macos-local.sh)：

```sh
.agents/skills/release/scripts/release-macos-local.sh [--platform darwin/arm64,darwin/amd64] [--skip-notarize] [--upload] [--no-op] [--check-env]
```

脚本行为与环境变量（优先在本机安装了 `op` 且无本地 `.env.release` 时，通过 `op run --env-file=.env.release.tpl` 将 1Password `Release` 库凭据纯内存注入子进程，落盘零明文；也可读取本地 `.env.release` 或加 `--no-op` 走本机回退，均不覆盖已导出变量）：
- [`.env.release.tpl`](../../../.env.release.tpl)：记录 `op://Release/apple-signing/...` 与 `op://Release/mcp-gateway-release/updater_private_key` 引用；可用 `--check-env` 快速校验 1Password 注入结果而不触发完整编译。
- `MACOS_SIGNING_IDENTITY`：未设置时默认由 `.env.release.tpl` 注入，或回退读取 Keychain 中第一个 `Developer ID Application:` 证书。
- `MACOS_NOTARY_PROFILE`：未传 `--skip-notarize` 时由 `.env.release.tpl` 注入或默认为 `notary`（通过 `xcrun notarytool store-credentials` 预先存储）。
- `MYGO_UPDATER_PRIVATE_KEY`：未设置时优先由 `.env.release.tpl` 内存注入，或回退读取 `~/Library/Application Support/mygo/update-keys/mcp-gateway/mygo-update.key`；传入 `--upload` 时必须存在有效私钥。
- 先执行 `CGO_ENABLED=0 go test -count=1 ./...`，再调用 `node scripts/build-channel.mjs package stable ...`；传入 `--upload` 时会经过 [release-policy.mjs](../../../scripts/release-policy.mjs) 检查。

仅需本机验证 Stable 打包（不签名公证、不上传）时：

```sh
make release
# 或跳过 DMG，只验证 .app 身份与双渠道隔离：
node scripts/build-channel.mjs package stable -skip-dmg
make package && python3 .agents/skills/desktop-dev/scripts/verify-build-channels.py
```

## 独立插件发布（`plugin-vX.Y.Z`）

客户端插件可脱离桌面 App 独立发版，使用 `plugin-vX.Y.Z` tag，由 [.github/workflows/plugin-release.yml](../../../.github/workflows/plugin-release.yml) 从已合入 `origin/main` 的提交构建：

- **版本来源**：插件发布版本直接取自 tag（`X.Y.Z`）；[profiles.json](../../../internal/buildinfo/profiles.json) 的 `pluginVersion` 记录 App 随附的插件基线版本，`version` 记录 App 版本。
- **插件 API 级别（兼容矩阵）**：[profiles.json](../../../internal/buildinfo/profiles.json) 的 `pluginApi.level` 是 App 提供的插件契约版本，`pluginApi.minLevel` 是 App 仍支持的最低插件级别；插件清单写入构建时的 `api_level`，App 只提供 `minLevel ≤ api_level ≤ level` 的 Release。契约面包括 `discover_tools` / `invoke_tool` 的 MCP schema、`gateway-hook` 调用的 Gateway HTTP 接口、skills 与规则中使用的 `mgw` 命令及输出，以及安装器渲染模板的占位变量。改动契约面时：插件需要新能力则在同一 PR 将 `level` +1（新插件只会提供给新 App）；App 不再兼容旧插件则同时提高 `minLevel`（旧插件在新 App 中显示为需要更新）。仅升级 App 或插件版本号而契约不变时，不改动级别。契约面由 [plugins/contract](../../../plugins/contract/README.md) 下按级别保存的快照强制：`go test ./...`（CI 与插件发布流水线均运行）发现契约变化而级别未升时失败，并给出升级与记录快照的步骤。
- **签名产物与构建器**：工作流按 macOS 与 Windows 的 arm64、amd64 架构和渠道（`stable`、`dev`）分别编译 `cmd/gateway-hook`，再通过 [cmd/gateway-plugin-release](../../../cmd/gateway-plugin-release/main.go) 生成签名清单 `plugin-<channel>-darwin-<arch>.json` 及对应的 `plugin-<channel>-darwin-<arch>-hook`。Windows 资产使用 `windows-<arch>`，Hook 文件名带 `.exe`。清单包含 6 个客户端的插件模板、版本、平台、渠道、插件 API 级别以及 Hook 的 SHA-256 和字节数。
- **签名域与 Release 隔离**：签名复用 `MYGO_UPDATER_PRIVATE_KEY`（Ed25519），消息前缀使用专用插件签名域 `mcp-gateway/plugin-release/v1\n`（与桌面更新器归档摘要隔离）。发布时使用 `--latest=false` 保留独立 tag，不覆盖 GitHub 最新正式 App Release，桌面 App 更新器继续指向最新 App Release。
- **后台检查与退避策略**：Gateway 启动后按上次成功检查时间决定是否拉取，此后每 6 小时检查一次；后台检查只获取并校验清单，不自动覆盖安装。网络错误按 15 分钟、1 小时、6 小时退避；若 GitHub 返回更长的重试等待时间，则采用服务端要求。用户可在桌面端「连接客户端」或运行 `mgw plugin check` 立即检查。
- **应用更新与收据追踪**：用户触发更新后，Gateway 校验 Hook 哈希与字节数，将清单和 Hook 缓存在版本目录，再由现有安装器写入本机 MCP 地址、Hook 参数与客户端配置。每个客户端的安装收据单独记录其实际使用的插件版本。Gateway 只更新自身管理的安装，宿主自行管理的插件由宿主更新。
