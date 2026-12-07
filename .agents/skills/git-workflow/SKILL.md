---
name: git-workflow
description: "管理 mcp-gateway 的分支、.worktrees/ 隔离工作区、依赖与端口准备、提交、GitHub PR 和合并后清理。开始任何代码修改、创建或移除 worktree、提交、开 PR、合并或整理分支时使用。"
---

# Git Workflow

本 skill 拥有 `mcp-gateway` 的 Git 与 worktree 操作流程。远端为 GitHub `DengNaichen/mcp-gateway`（`origin`）。

## 开始前检查

修改前先核对当前状态，并 fetch `origin/main`：

```sh
git status --short --branch
git worktree list --porcelain
git fetch --no-tags origin +refs/heads/main:refs/remotes/origin/main
```

- 目标 worktree dirty、分叉或基线不明时，先弄清归属；不静默 `stash`、覆盖或混入他人工作。
- 主 checkout 已有未提交改动时不要强行切换分支；新开功能分支请直接在 `.worktrees/` 创建独立 worktree。

## 分支

- `main` 是唯一长期分支，只通过 PR 修改；不直接在 `main` 上开发或提交功能代码。
- 一个独立交付对应一个分支、一个 PR、最多一个可写 worktree。命名采用 `<type>/<short-name>`（如 `feat/...`、`fix/...`、`refactor/...`、`docs/...`、`chore/...`），小写、连字符分隔。
- 有实现依赖时使用堆叠分支（以前置分支为基线）；前置 PR 合并后，用 `git rebase --onto origin/main <前置分支合并前 head> <当前分支>` 接回 `main`，核对 PR diff 无多余提交后再推送。
- 分支合并后即删除，**不复用**。rebase 与 squash 合并都会在 `main` 上生成新的提交，分支提交不会成为 `main` 的祖先，不可用 `git branch -d` 或文件名/年龄推断已合并，须通过 PR 记录确认（见[合并后清理](#合并后清理)）。

## Worktree

### 位置与归属

- **主 checkout**（`git worktree list --porcelain` 第一项，即 `~/Developer/mcp-gateway`）停在干净的 `main`，只用于同步、清理与默认启动。
- **手工、脚本及 Herdr 创建的所有 worktree 统一收拢在 `<主 checkout>/.worktrees/<branch-slug>`**（分支名中的 `/` 替换为 `-`），已在 `.gitignore` 中忽略（`/.worktrees/`）。
  - **严禁**将 worktree 平放在 `~/Developer/`（如 `../mcp-gateway-*`）或 `/tmp` 下。
  - 若使用 `herdr worktree create` 直接创建，必须显式传入 `--path <主 checkout>/.worktrees/<branch-slug>`；推荐优先运行 `.agents/skills/git-workflow/scripts/new-worktree` 后再挂入 Herdr：
    ```sh
    .agents/skills/git-workflow/scripts/new-worktree <branch>
    herdr worktree open --cwd <主 checkout> --path <输出路径> --label <name> --no-focus
    ```
- **宿主自行管理的 worktree**（如 Antigravity swarm 的 `~/.gemini/antigravity-cli/worktrees/`、Claude Code `.claude/worktrees/`、Codex `~/.codex/worktrees/`）由宿主管理位置与生命周期，不受 `.worktrees/` 位置限制，但同样须运行 setup 与提交前验证。

### 创建与初始化

```sh
.agents/skills/git-workflow/scripts/new-worktree <branch> [--base <ref>] [--no-setup]
```

实现见 [scripts/new-worktree](scripts/new-worktree) 与 [scripts/setup-worktree](scripts/setup-worktree)：

- 默认基线为 `origin/main`；脚本只 fetch 所选基线分支，fetch 失败立即中止，**不使用过期本地缓存**。
- 新分支以 `--no-track` 创建，不把 `origin/main` 继承为 upstream；首次推送使用 `git push -u origin <branch>`。
- 已有本地分支直接检出，不要传 `--base`；若分支已在其他 worktree 检出则报错并打印现有路径。
- 创建后自动运行 `.agents/skills/git-workflow/scripts/setup-worktree --if-needed`（纯文档任务可传 `--no-setup`）：
  - Go module/build cache 跨 worktree 原生共享，无需重复下载。
  - macOS 同卷 APFS 下，遍历前端目录（`cmd/gateway-desktop/frontend`、`prototypes`、`ui`、`landing`）：若主 checkout 已有 `node_modules` 且 `package-lock.json` / `package.json` hash 一致，则通过 `cp -cR` 写时复制克隆到临时目录、清掉 `.vite` 缓存后原子重命名发布；不匹配时跳过并提示运行 `npm ci --prefer-offline`。
  - 为次级 worktree 生成独占端口槽位与数据目录（见下节）。

### 运行时隔离

实现位于 [scripts/worktree-runtime.mjs](scripts/worktree-runtime.mjs)：

- **主 checkout 保持默认端口与目录**：后端/桌面端 `127.0.0.1:8789`、数据目录 `data/dev`，不生成 `.env.worktree`。
- **次级 worktree** 根据其 canonical 路径派生稳定 12 位 hex ID 与独占槽位 `1–99`，写入 Git 忽略的 `.env.worktree`（权限 `0600`）：
  - 后端地址 `GATEWAY_DEV_ADDR=127.0.0.1:<8800+slot>`（避开 Stable `8788` 与 Dev `8789`）
  - 本地数据目录 `GATEWAY_DEV_DATA_DIR=<worktree>/data/dev`
- **本地开发密钥同步（`.env.tpl` -> `.env`）**：
  - 仓库通过 [`.env.tpl`](../../../.env.tpl) 记录 `op://Dev/...` 引用，不含明文密钥。首次初始化或轮换密钥时运行 `.agents/skills/git-workflow/scripts/setup-worktree --inject`（或 `node .agents/skills/git-workflow/scripts/worktree-runtime.mjs inject`）通过 1Password CLI 生成权限 `0600` 的受管 `.env`。
  - 主 checkout 已存在 `.env` 时，次级 worktree 在运行 `setup-worktree` 时会自动同步生成受管 `.env`（无需重复触发 Touch ID），并在 `worktree-runtime.mjs clean` 时随 `.env.worktree` 一并回收，确保无 `--force` 的 `git worktree remove` 正常通过。
- 若 `.env.worktree` 或 `.env` 已存在且不含托管 marker（手工创建文件），脚本拒绝覆盖或删除。
- 需要多个 worktree 并行启动服务时使用：
  ```sh
  node .agents/skills/git-workflow/scripts/worktree-runtime.mjs run api
  node .agents/skills/git-workflow/scripts/worktree-runtime.mjs run desktop
  ```
- Go 单元测试（`t.TempDir()`）与验证脚本（`127.0.0.1:0`）天然隔离，可直接运行，不占用固定槽位端口。

### 清理

#### 编译产物

- `make clean-check` 预览、`make clean` 删除当前 checkout 的 `bin/`、`build/` 和历史裸文件 `gateway-desktop`，入口为 [clean-build-artifacts.py](scripts/clean-build-artifacts.py)。
- 跨 worktree 巡检：`python3 .agents/skills/git-workflow/scripts/clean-build-artifacts.py --all-worktrees --temp-builds`，核对后加 `--apply`。脚本跳过占用、近期更新等不宜删除的目标；有跳过项或检查失败时返回非零。不要与构建并发运行。
- 临时构建/验收后清理本会话闲置产物；交付包、待审阅截图与排障证据保留。运行数据、凭据、已安装应用和其他项目产物不在清理范围，不使用 `git clean -fdx`。
- 共享 Go cache 不随日常清理或分支回收清空；用户要求释放缓存时显式加 `--go-cache --apply`，说明后续会重编译。保留依赖缓存，不使用 `go clean -modcache`。

修改脚本后运行：`python3 -B .agents/skills/git-workflow/scripts/test-clean-build-artifacts.py`。

#### Worktree

- 未合并或放弃的 worktree：确认工作区干净且无占用进程后，执行：
  ```sh
  node .agents/skills/git-workflow/scripts/worktree-runtime.mjs clean <worktree路径>
  git -C <主 checkout> worktree remove <worktree路径>
  ```
- **严禁使用 `git worktree remove --force`**，不静默丢弃未提交或未推送改动。
- 停止本会话启动的后台进程只按 PID 精准停止，不使用宽泛的 `pkill -f` 误杀其他 worktree 或主 checkout 服务。

## 提交与验证

### GitHub Actions

PR 和 `main` 推送先检查 Markdown 链接，再按改动选择 Go 测试、站点、原型、工作流或维护工具检查。Go 源码变更覆盖改动包和依赖它的包，测试文件变更覆盖所在包，契约变更覆盖消费它的包。共享依赖、未知路径或无法定位的包会运行完整的普通 Go 测试。`Checks (Linux)` 汇总结果并作为合并门禁。

夜间和手动 CI 运行全量 Go 测试（Linux + 原生 macOS）、race、Stable 渠道、落地页、macOS 交叉打包和 Windows 全量编译/核心与运行时测试及安装包验收。应用与插件正式发布按各自的 tag 运行发布验证。

### Git hooks（lefthook）

配置见 [lefthook.yml](../../../lefthook.yml)，lefthook 固定在独立的 [tools/go.mod](../../../tools/go.mod)（不进入应用模块依赖图，Dependabot 单独跟踪 `/tools`）；[scripts/setup-worktree](scripts/setup-worktree) 将其构建到公共 git 目录下的 `lefthook-bin/` 并执行 `install`（幂等；手动运行用 `go tool -modfile=tools/go.mod lefthook ...`；hook 位于所有 worktree 共享的公共 git 目录，在执行提交的 worktree 内运行该 worktree 的 `lefthook.yml`）。主 checkout 需自行运行一次 `.agents/skills/git-workflow/scripts/setup-worktree`。

- `pre-commit`（仅暂存的 `*.go`，无 Go 文件时跳过，通常 1–3 秒）：`golangci-lint fmt -d` 只检查格式、不改文件，失败时提示运行 `golangci-lint fmt` 并重新暂存；`golangci-lint run --new-from-rev=HEAD` 只对涉及的包报告新增问题。逻辑见 [scripts/precommit-go](../../../scripts/precommit-go)，从 `PATH` 或 `$(go env GOPATH)/bin` 查找 `golangci-lint`，缺失时提示安装 v2.15.0。
- `pre-push`：运行 `python3 scripts/check-foundation.py`（约 1 秒）。
- 不在 hook 中运行 `go test` 与 race 套件，仍须按下节手动验证。
- 紧急绕过：`LEFTHOOK=0 git commit ...`（或 `git push`）；绕过后须自行保证 CI 通过。

按改动范围运行对应验证（对齐 CI）：

```sh
CGO_ENABLED=0 go test -count=1 ./...
python3 scripts/check-doc-links.py
node --test scripts/release-policy.test.mjs .agents/skills/git-workflow/scripts/worktree-runtime.test.mjs
```

- 修改原生桌面端或发布脚本时按需运行 `make package`、`.agents/skills/desktop-dev/scripts/verify-desktop-theme.py`、`.agents/skills/desktop-dev/scripts/verify-build-channels.py`。
- 逐文件 `git add <path>`，不用 `git add -A` / `git add .`，避免混入无关改动或 `.DS_Store`。

### 提交粒度

PR 默认以 rebase 方式合并，分支上的每个提交都会原样进入 `main`。推送前确认：

- 每个提交是一个可独立说明的改动单元，标题遵循 `<type>(<scope>): <summary>`，正文写清动机与取舍。
- 每个提交单独编译通过；不留 `wip`、`fixup`、`address review` 之类的提交。
- 需要整理已有提交时用非交互方式：从基线逐个 `git cherry-pick`，对需要改写的提交 `git commit --amend`，完成后用 `git diff <整理前> HEAD` 确认代码树不变。
- 按真实的改动边界拆分提交，不为凑数量拆分。

## Pull Request

- 显式推送分支：`git push -u origin <branch>`。
- 在 `DengNaichen/mcp-gateway` 以 `main` 为基线、`<branch>` 为源分支创建 PR，写明改动内容、实际运行的验证命令与结果。
- **“开 PR”与“合并”是两次授权**：仅要求创建 PR 时，交付 PR 链接后停止，不自动合并或开启 auto-merge。
- 合并方式：默认 rebase，保留每个提交。只有分支提交无法整理成独立单元的小改动才用 squash。仓库要求线性历史，不使用 merge commit。

## 合并后清理

PR 合并后从干净的**主 checkout** 运行 [scripts/finish-branch](scripts/finish-branch)：

```sh
.agents/skills/git-workflow/scripts/finish-branch <branch> --dry-run
.agents/skills/git-workflow/scripts/finish-branch <branch>
```

脚本按顺序执行以下核对与清理（任一步不满足即停止）：
1. 查询 `DengNaichen/mcp-gateway` 上 `<branch>` 的 PR 记录，确认存在唯一已合入 PR。
2. 校验本地分支与 `origin/<branch>` 的 SHA 都严格等于 PR 的 `headRefOid`。
3. 确认目标 worktree 无未提交或未跟踪文件，且主 checkout 处于干净的 `main`，fast-forward 到 `origin/main` 并验证 `mergeCommit` 已进入 `origin/main`。
4. 运行 `node .agents/skills/git-workflow/scripts/worktree-runtime.mjs clean <worktree>` 并 `git worktree remove <worktree>`。
5. 删除本地分支（`git branch -D`）并以 `--force-with-lease=<branch>:<headRefOid>` 删除远端分支，最后 `git fetch --prune` 并输出最新 `git worktree list`。
