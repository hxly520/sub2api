# Sub2API v0.2.28-52t.1 升级交接

日期：2026-12-08（Asia/Shanghai）。这是实施中的候选记录，不是生产已切换证明。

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

- 官方精确版本/Tag/Release 核验：completed。
- 本地合并、媒体回官方及全局引用清理：in progress。
- 本地前端/后端/积分/媒体 fixture：pending，以下只记新候选实际结果。
- 隔离 PostgreSQL 迁移/事务/并发与历史Key隔离：pending。
- PR、同Tag CI/安全、Release归档/GHCR、服务器镜像缓存：pending。
- 用户人工切换、生产业务验收、工作台部署：pending。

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
