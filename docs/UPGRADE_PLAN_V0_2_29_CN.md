# Sub2API v0.2.29 兼容升级计划

日期：2026-12-14  
状态：兼容合并、验证、Release 和 GHCR 发布已完成；镜像已缓存到生产服务器，容器切换由维护者手动执行。

## 版本与源

- 官方目标：`v0.2.29`，commit `b0d97176144fddc6e860a011bb43e10397650165`（截至 2026-12-14，GitHub 官方 Latest Release）。
- 私有升级前端：`4085ae554`，其中 `origin/main` 为 `61519a73f`，额外提交只记录工作台镜像缓存证据，升级保留该历史。
- 共同基线：官方 `v0.2.28` commit `aa5d53fe81509314f371d53e3b3aa6495ac88b00`；上一私有候选 Tag 为 `v0.2.28-52t.1`。
- 候选分支：`codex/upgrade-v0.2.29-52t`；候选版本：`0.2.29-52t.1`。

## 官方更新摘要

`v0.2.29` 增加 GPT-6.3 Astra 全链路支持及定价、OpenAI API Key 自定义中转 Fast/Ultrafast 档位计费配置、OAuth 自动重置卡 5h/7d 独立触发窗口；扩展分组推理强度上限处理，并修复模型映射/透传下的模型冷却调度问题。官方版本相对 `v0.2.28` 的差异约 88 个文件，主要触及 OpenAI 模型元数据、账号设置、服务档位计费、WebSocket/Responses 与发布依赖。

## 保留的私有功能

| 功能 | 合并要求与验收点 |
|---|---|
| 积分/签到 | Sub2API 同库桥接与独立 `points-system`、管理设置、嵌入页面、幂等/权限边界；执行 points 全量单测、vet、隔离 PostgreSQL 集成门禁。 |
| TTFT/首字 Token | 保留真实首字耗时和调度画像；失败 attempt 不污染样本，不增加私有重放。 |
| Codex 48 KiB 保护 | 保留 `x-codex-turn-state` 单值上限和部署响应头缓冲契约；重测边界值与拒绝路径。 |
| KeyingPay V2 | 保留支付配置、签名/金额核验、幂等回调、查询/退款适配及兼容测试。 |
| 首页/帮助/导航 | 保留现有未登录首页、帮助静态资产及导航；不改登录后 Dashboard，不涉及独立工作台。 |
| 部署维护脚本 | 保留 `docker-compose` 旧命令兼容脚本及渠道监控定时开关脚本，只更新确有必要的文档/CI适配。 |
| 迁移兼容 | 保留私有迁移完整文件名/checksum；精确保留 246 分组生图开关状态逻辑，194 提链迁移继续按文件名跳过。未知 checksum 必须失败关闭。 |

## 官方优先与退役边界

- 同类冲突以官方 `v0.2.29` 为主，包括 API 网关、协议转换、账号选择/冷却、重试、计费、缓存、模型支持与普通管理功能。只对上述保留功能做窄范围适配和回归。
- 提链/额度卡保持退役；其历史账本只审计，不恢复代码、路由或退款路径。
- 私有媒体冻结/核销 worker、非官方 OpenAI 通用视频路径和私有图片/视频签名代理继续退役；图片/视频入口、失败处理与计费遵循官方行为。
- 本次只更新 Sub2API 镜像；不构建/替换生图工作台、积分服务镜像，不改生产容器、数据库、Redis、Nginx、静态站点或环境配置。

## 冲突与处理记录

- 官方与私有修改路径交集 25 项，重点为 OpenAI gateway/forwarding、account/billing、WebSocket、upstream model、前端 OpenAI 账号表单与 i18n、依赖和 release workflows。逐项以官方行为为基线，验证 TTFT/长上下文/48KiB 等独有契约仍在。
- 当前已解决的文本冲突：`DEV_GUIDE.md` 保留私有仓库及部署/积分说明并同步后端 Go `1.27.5`；`backend/cmd/server/VERSION` 设为 `0.2.29-52t.1`；英文/中文账号设置 i18n 同时保留官方服务档位设置文案及私有长上下文分组优先说明。代码冲突数和所有修改须在最终提交复核。
- 官方 `v0.2.28..v0.2.29` 没有新增 `backend/migrations` 文件；私有迁移及 checksum 不改。


- 安全扫描工具链：points-system 的 `go.mod` 最低版本保持 `1.27.4`，仅将 `points-security` job 固定用已修复标准库漏洞的 Go `1.27.5` 扫描；不构建、不发布、不替换积分服务镜像。

## 验证和发布门禁

1. `git diff --check`、冲突标记扫描、版本/Tag一致性、迁移文件/checksum审计。
2. 后端 `make test-unit`、`make test-integration`、静态检查/安全扫描；私有点位回归涵盖积分/签到、KeyingPay、TTFT、长上下文/倍率、48 KiB、246开关保留、194跳过及官方 GPT-6.3/服务档位计费。
3. 前端 `pnpm install --frozen-lockfile`、`make test-frontend`、lint/typecheck/build；独立积分 Go 测试/vet 与隔离 PostgreSQL 集成。
4. **已完成：** PR #24 与 Release CI 全部通过；精确合并提交 `5de54a895889aa309376bdc19f27616fcfbb809c` 创建 annotated Tag `v0.2.29-52t.1`。Release workflow #49249441629 成功，checksums、GHCR 多架构 digest、OCI revision 已核验，详见 `RELEASE_V0_2_29_52T_1_CN.md`。
5. **已完成：** 将精确版本镜像拉取缓存到生产服务器；仅执行 `docker pull`，前后容器 ID/镜像/状态不变。维护者仍需手动替换 Sub2API 容器；本任务未执行 Compose、迁移、重启或改动积分/工作台/数据库/Redis/Nginx 等其他容器。

任何尚无本地输出或同 Tag CI 证据的项目均标记 `pending`；Release 不等于生产已切换。当前生产镜像未在本轮重新连接核验。
