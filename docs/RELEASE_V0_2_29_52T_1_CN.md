# v0.2.29-52t.1 升级交接

> 状态：实施中（2026-12-14）。用户已确认升级；本文件只登记可复核证据。`pending` 不等于成功，镜像发布不等于生产切换。

## 源码身份

- 官方 Release/tag：`v0.2.29`，commit `b0d97176144fddc6e860a011bb43e10397650165`。
- 私有候选：`codex/upgrade-v0.2.29-52t`，候选版本 `0.2.29-52t.1`。
- 私有升级前工作树 tip：`4085ae554`；私有远端 `origin/main` 当时为 `61519a73f`。保留了仅更新工作台镜像缓存记录的本地文档提交。
- 官方共同基线：`v0.2.28` `aa5d53fe81509314f371d53e3b3aa6495ac88b00`。
- 版本文件要求：Tag 树中 `backend/cmd/server/VERSION` 必须为 `0.2.29-52t.1`。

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
| Merge ancestry、冲突审查、迁移审计 | pending | 本地 merge 进行中 |
| `git diff --check`、后端单元/集成 | pending | 待执行 |
| 前端测试、类型、lint、build | pending | 待执行 |
| 积分系统单测/vet/PostgreSQL集成 | pending | 待执行 |
| GitHub PR CI、安全扫描 | pending | 待推送/运行 |
| 精确 annotated Tag Release | pending | PR 合入后执行 |
| GHCR 多架构镜像 digest / OCI revision | pending | Release 后核验 |
| 服务器手工替换 | 由维护者执行 | 本任务不连服务器、不操作任何容器 |

## 生产边界与回滚

本次只构建并发布 Sub2API 镜像至既有 GHCR，不拉取/替换服务器容器，不变更积分、工作台、Postgres、Redis、Nginx 或静态站点。服务器当前 Sub2API 版本未在本轮重新核验。维护者切换前应自行确认数据库备份、当前镜像和回滚 Tag；数据库迁移若后续版本引入则按 forward-only 规则处理。回滚镜像不代表回滚数据库。
