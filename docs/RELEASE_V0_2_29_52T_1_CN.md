# v0.2.29-52t.1 升级交接

> 状态：升级合并、CI、Release 与 GHCR 镜像发布均已完成（2026-12-14）。候选镜像已仅拉取缓存到生产服务器；Sub2API 生产容器仍保持原镜像，未重启/替换，等待维护者手动切换。

## 源码身份

- 官方 Release/tag：`v0.2.29`，commit `b0d97176144fddc6e860a011bb43e10397650165`。
- 私有升级分支：`codex/upgrade-v0.2.29-52t`，PR #24 于 2026-12-14 合并；私有发布 Tag `v0.2.29-52t.1` 指向 `5de54a895889aa309376bdc19f27616fcfbb809c`。
- 私有升级前工作树 tip：`4085ae554`；私有远端 `origin/main` 当时为 `61519a73f`。保留了仅更新工作台镜像缓存记录的本地文档提交。
- 官方共同基线：`v0.2.28` `aa5d53fe81509314f371d53e3b3aa6495ac88b00`。
- 官方最新稳定 Release 已核验为 `v0.2.29`（官方 GitHub Release，2026-12-12 发布）；版本文件与镜像标签为 `0.2.29-52t.1`。
- Release workflow #49249441629 全部成功，head `5de54a895889aa309376bdc19f27616fcfbb809c`。
- GHCR 镜像：`ghcr.io/hxly520/sub2api:0.2.29-52t.1`；OCI index digest `sha256:896a885f3ab972d8b3f4e715ac2467173ff93879f5475cf3a1a17e69c6a2108d`。linux/amd64 manifest `sha256:585d7747998e479773593fa1273572c0d2ad210f5fe81e77a318eb931d6b8971`，linux/arm64 manifest `sha256:a58811fc66cd1352345eaba684c3fa17472cd24cde5688d39229ab48b367a33f`。
- 镜像 config digest `sha256:9b5353b0026912728fd0649d9f6e5c96a85344355e774d9977a3e4894d634361`，OCI labels `version=0.2.29-52t.1`、`revision=5de54a895889aa309376bdc19f27616fcfbb809c`，与 Release Tag 一致。
- Release 附件 `checksums.txt` 中各归档 SHA-256 与 GitHub Release API 的资产 digest 一致。

## 兼容范围

保留积分/签到桥接及服务、TTFT 调度画像、Codex 48 KiB 响应头保护、KeyingPay V2、未登录首页/帮助/导航、部署辅助脚本和迁移兼容。提链/额度卡继续退役；私有媒体冻结/核销与非官方视频/图片代理继续退役；网关、协议、计费、重试、缓存、账号调度和图片/视频行为使用官方实现。工作台独立镜像不在本次范围。

## 数据库迁移

- 官方 `v0.2.28..v0.2.29` 新增迁移：无。
- 私有既有迁移文件名/checksum必须逐字保留；`194_link_cards.sql` 由当前 runner 按完整文件名跳过；246 分组生图功能保留状态的 checksum 特例继续需精确审计。
- 未连接生产数据库，不执行迁移/写入。


- 安全扫描工具链：points-system 的 `go.mod` 最低版本保持 `1.27.4`，仅将 `points-security` job 固定用已修复标准库漏洞的 Go `1.27.5` 扫描；不构建、不发布、不替换积分服务镜像。

## 测试与发布状态

| 门禁/产物 | 状态 | 证据 |
|---|---|---|
| Merge ancestry、冲突审查、迁移审计 | 通过 | PR #24 合并至私有 `main`；Tag 指向合并提交 |
| PR CI / Release CI / 安全门禁 | 通过 | Release workflow #49249441629 的质量、安全、构建、发布 jobs 全部 success |
| 前端全量测试、类型检查、生产构建 | 通过 | 407 个 Vitest 文件、3455 个测试通过；类型检查与 build 通过 |
| 积分服务单测/vet/PostgreSQL 集成 | 通过 | GitHub Release CI points-system 门禁通过 |
| Linux 后端单元/集成、lint、安全扫描 | 通过 | GitHub Release CI 相应 jobs 全部 success |
| Windows 本机后端单测 | 环境限制 | 本机缺少 `sh` 且 cgroup symlink 权限受限；以 Linux CI 结果为准 |
| Release 附件 checksums | 通过 | `checksums.txt` 与 Release API 各资产 digest 一致 |
| GHCR 多架构镜像 digest / OCI revision | 通过 | 见“源码身份”部分；amd64/arm64 与 tag revision 核对一致 |
| 生产服务器镜像缓存 | 已完成 | 只执行精确版本 `docker pull`；拉取前后运行容器 ID、镜像和状态一致 |
| 生产容器切换 | 等待维护者 | 当前 Sub2API 仍运行 `0.2.28-52t.1`，健康状态未变化；本任务未执行 Compose、重启或替换 |

## 生产边界与回滚

本次仅构建并发布 Sub2API 镜像，并在服务器缓存该精确版本；没有执行 Compose、迁移、容器重启或镜像替换。拉取前后 `sub2api`、积分服务、Postgres、Redis 的运行容器身份/镜像/状态未变化，磁盘占用从 60% 到 61%（可用空间仍约 13 GiB）。未更改生图工作台、Nginx 或静态站点。维护者手动切换前应自行确认数据库备份、当前镜像和回滚 Tag；数据库迁移若后续版本引入则按 forward-only 规则处理。回滚镜像不代表回滚数据库。
