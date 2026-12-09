# Sub2API v0.2.28-52t.1 升级交接

更新日期：2026-12-09（Asia/Shanghai）。候选版本已发布并缓存到生产服务器；生产容器仍由用户手动切换，本文不代表已上线。

## 身份与范围

- 起点 `731bc2546c4d272ff03bbd63aecc2c13d44a0f03`，官方 `aa5d53fe81509314f371d53e3b3aa6495ac88b00`，共同基线 `5c2982a81b46e2142d0143d2f83c1ce9c4da1d24`。
- 分支 `codex/upgrade-v0.2.28-52t`；候选版本 `0.2.28-52t.1`。
- 用户已确认官方重试和媒体实现优先，停用非官方 OpenAI 通用视频链路；保留积分、TTFT、48KiB保护、可盈支付、首页/帮助及退役 Key 隔离。
- 主镜像仅上传缓存，由用户人工 Compose 替换；不替换积分、数据库、Redis 等其他容器。工作台图片官方接口兼容单独交付。

## 生产只读盘点

2026-12-08 晚间（北京时间）SSH成功，只执行容器/数据库只读查询：

- Sub2API `ghcr.io/hxly520/sub2api:0.2.24-52t.1`；工作台 `ghcr.io/hxly520/infinite-canvas:v0.16.0-52t.1`；积分 `ghcr.io/hxly520/sub2api-points:0.1.169-b64a0110ab2c`。主服务/积分/数据库/Redis健康，工作台无healthcheck。
- 旧私有 `media_balance_holds` 审计表：captured 3318，released 414，其他状态 0。此为查询时点；它不代表候选仍运行私有冻结/核销逻辑。人工切换前只读复查非终态，不将其自动清算、退款或当成官方 batch 状态。
- 旧私有 `media_generation_tasks` 审计表：image completed 2；video completed 15、failed 1；旧 creating 36、pending 1、queued 1 的更新时间停留在2026年7月。新候选不恢复或重新执行旧任务、不自动核销或退款。
- 不清零 `users.frozen_balance`，官方 batch 共用该字段。
- 未写配置、账户extra、资金数据或迁移历史；未重启/切换任何容器，未发送付费生图/视频请求。

## 验证状态

- 官方最新稳定版核验：官方仓库当前最新稳定 Release 为 `v0.2.28`（2026-12-07 发布）；本私有发布基于该版本。
- Sub2API 兼容合并 PR #20：已于 2026-12-09 合并，merge commit `7200eef85feebe1e4ea6ceb63de66165956b81de`。
- 合并前本地修正 commit `5266724dd` 不在发布 Tag 内；正式发布的 CI、校验和镜像均以不可变 Tag 所指 `7200eef85feebe1e4ea6ceb63de66165956b81de` 为准。
- 同 Tag Release workflow `48307491447`：成功；quality/security gates、前后端及积分测试、各平台构建与 Release 发布全部通过。
- Release `v0.2.28-52t.1` 已发布；GHCR 镜像及服务器缓存证据见下节。
- 工作台同步图片修复 PR #8 已于 2026-12-09 合并，merge commit `e3232f3eb296962f56bbe8195f3b56000f354278`；主线镜像已拉取缓存到生产服务器，但未替换/重启工作台容器。
- 用户手动切换 Sub2API、切换工作台候选镜像及生产业务验收：pending。


## 发布与镜像缓存结果（2026-12-09）

- Sub2API Release：`v0.2.28-52t.1`，Release 页面：https://github.com/hxly520/sub2api/releases/tag/v0.2.28-52t.1。
- Release workflow `48307491447`：success。GHCR 引用：`ghcr.io/hxly520/sub2api:0.2.28-52t.1`；manifest digest `sha256:29299f85af468ab215fd567a1088e498d0dd6af77ac4efdc7410264515b24cda`；OCI revision `7200eef85feebe1e4ea6ceb63de66165956b81de`；OCI version `0.2.28-52t.1`。
- 服务器仅执行 `docker pull ghcr.io/hxly520/sub2api:0.2.28-52t.1`，并核验本地 digest / revision / version 与 Release 一致。**没有**执行 Compose、重启、停止、重建或替换任何容器。
- 拉取前后 Sub2API 运行容器均保持 `ghcr.io/hxly520/sub2api:0.2.24-52t.1`、healthy；工作台、积分、Postgres、Redis 容器引用和运行状态未变。拉取后根分区仍有约 13 GB 可用空间。
- 工作台 PR #8 `https://github.com/hxly520/infinite-canvas/pull/8` 已合并，merge commit `e3232f3eb296962f56bbe8195f3b56000f354278`；workflow `48313194692` 成功，`latest` / `sha-e3232f3` 镜像 digest 为 `sha256:745b24083b85a69eedcdb53e61e3347a7b8626d1b24195580af7aef6445911a1`。该工作台镜像已仅拉取缓存到服务器，运行中的工作台容器仍为 `v0.16.0-52t.1`，未重启或替换。
- 本次没有发送生产生图/视频请求；服务器未进行数据库、Redis、Nginx、配置、账户、余额或迁移数据写入。

## 迁移

新增 `243_ollama_cloud_channel_monitor_provider.sql`，TrimSpace SHA256 `6d5c11e66f256cda8bd9faa0ae57cf30f06f62beb9341490a54e81e93c81cf5c`。所有私有媒体历史迁移原名/原checksum保留；不 DROP 表、不回写历史资金。

## 人工切换前后

1. 备份数据库、Compose/.env/config及旧镜像引用（备份不能阻塞长事务）。检查新镜像的 tag/digest/revision 一致。
2. 再次只读查询旧私有 hold 非终态数；若非0，先暂停切换并逐笔核验，不直接退款或清零。
3. 工作台使用官方同步图片生成/编辑，不依赖对象存储。只有当其他客户端明确使用官方后缀异步图片接口时，才核验其开关和对象存储配置；旧私有任务 ID 不得投入新官方任务接口。
4. 用户仅更换 Sub2API 服务；升级后官方迁移 forward-only，镜像回滚不等于数据库回滚。
5. 冒烟登录、普通 API、真实 usage、长上下文双倍计费、积分入口/桥接、支付回调幂等、官方图片/视频准入与旧Key失败关闭；主首页/帮助宿主资产应保持不变。
6. 新图片不得再指向私有 video image-content 代理；下载重试不重新发生成请求。生产付费测试需明确授权。

回滚参考 `0.2.24-52t.1` 的已核验不可变引用。注意：该旧镜像包含已退役的私有媒体冻结/代理和非官方视频代码；回滚可能重新开放这些路径，不能当作无条件自动回退。若因故障必须回滚，应先评估其与本次媒体决策的冲突并采取明确的入口隔离措施；不自动复活或处理历史任务，仍需审查新版迁移与在途请求。
