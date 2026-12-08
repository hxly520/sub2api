# 生产运维、只读盘点与版本交接

> **2026-12-08 当前升级边界**：只读快照显示生产 Sub2API 为 `0.2.24-52t.1`，尚未切换 v0.2.28 候选；快照及候选状态见 [`RELEASE_V0_2_28_52T_1_CN.md`](RELEASE_V0_2_28_52T_1_CN.md)，后续操作前须重新只读核验。候选媒体路由、任务、重试与计费全部遵循官方 v0.2.28；工作台用官方同步图片生成/编辑接口，不依赖对象存储；非官方 OpenAI 通用视频链路禁用。旧私有媒体 hold/task 仅审计，非终态查询为0，旧 video 非终态任务38条为2026年7月历史，不恢复、不自动退款或核销；不得清零官方 batch 共用的 `users.frozen_balance`。本次未改生产配置、数据库或容器。

本文档记录私有 Sub2API 的生产拓扑、只读盘点基线、镜像发布边界和版本交接流程。它只保存脱敏事实，不保存密码、API Key、数据库连接、证书私钥、Worker Secret、完整环境变量或原始日志。

> **历史边界（2026-11-21）**：v0.2.24 候选曾以移除提链/额度卡、保留私有媒体规则为范围。该记录已被 v0.2.28 决策取代；该版本的范围和生产证据见[历史交接](RELEASE_V0_2_24_52T_1_CN.md)，不得作为当前候选功能或当前生产状态依据。

> **历史发布与生产边界（2026-10-24）**：`v0.2.18-52t.1` 已发布并仅缓存服务器；提链/额度卡已从该发布源码移除，但当时生产仍 `0.2.15-52t.1`，没有因发布或缓存而停用旧入口，尚未完成新版本生产业务验收。历史接口、配置、账本和回滚步骤仅留审计，不作为恢复旧产品的指令；`194_link_cards.sql` 原文件/checksum/历史保留，runner 精确跳过，历史 Key 和非用户资金媒体冻结不得回落普通余额。

### 历史发布与生产快照（2026-10-24）

- 官方基线 `v0.2.18`，私有发布 [`v0.2.18-52t.1`](https://github.com/hxly520/sub2api/releases/tag/v0.2.18-52t.1) 已完成；后端与积分构建工具链 Go `1.27.3`，积分业务和生产镜像不变。PR [#17](https://github.com/hxly520/sub2api/pull/17) 已合入 `main`；annotated Tag object 为 `7b92303550f0b645a545f5a2e0a7771fe1396cdd`，发布源码、Tag peeled commit 与双平台 OCI revision 均为 `d16c14b135fe8de25ce73850db51040c1cd8d679`。后续纯文档提交不改变该不可变发布身份。
- 最终 PR HEAD `1f2b4158bc3c7874b860d47f4cc18ccf3d10b400` 的 [CI 40056021267](https://github.com/hxly520/sub2api/actions/runs/40056021267) 与 [安全扫描 40056021225](https://github.com/hxly520/sub2api/actions/runs/40056021225) 全通过；精确 Tag [Release 40056966532](https://github.com/hxly520/sub2api/actions/runs/40056966532) 18/18 jobs 成功，包含同 Tag 质量/安全与隔离 PostgreSQL 回归。实际 GoReleaser `v2.19.0`，`SIMPLE_RELEASE=false`、`DRY_RUN=false`；五平台归档、checksums 与双架构 GHCR 已回读核验。linux/amd64 归档完整下载校验通过，其余四项 API digest 与 checksums 一致，未宣称全部完整下载。
- 镜像 `ghcr.io/hxly520/sub2api:0.2.18-52t.1`，index `sha256:5a3abb7da355d5e9df8bf203aca79e84c53e5d6215720034580f01160bc262fc`，amd64 image/config ID `sha256:349f72bd5cf69d4f139412ac95cdc662fd7cb93cc52d571bf428800bee402101`。北京时间 **2026-10-24 11:30:30–11:31:06**（UTC `03:30:30–03:31:06Z`）服务器仅 pull 缓存，并通过无网络、只读、无挂载、覆盖 entrypoint 的 `-version` / `pg_dump --version` 冒烟；五生产容器的 ID、镜像、启动时间、健康状态、重启数严格不变。
- 生产仍运行 `ghcr.io/hxly520/sub2api:0.2.15-52t.1`、healthy、restart `0`；积分既有 restart `1` 未变，工作台没有 healthcheck，不误写为 healthy。没有执行 Compose、生产迁移或重启，未修改 PostgreSQL、Redis、Nginx、其他容器或宿主首页/帮助静态资产。镜像缓存不等于生产切换，人工切换及新版本生产业务验收仍待维护者执行。
- **该 bullet 为 v0.2.18 历史发布范围，不是当前候选声明**：当时保留私有媒体冻结/核销等实现；这些媒体规则已于 2026-12-08 退役。积分/签到、TTFT、Codex 48 KiB 头部保护、可盈支付、首页与帮助仍属于当前保留范围。
- 用户确认分组生图开关 true/false 均保留。官方 `246_enable_gemini_image_generation_groups.sql` 文件/checksum 不改，runner 仅对精确文件名及已审查 hash 不执行开启 SQL，首次同事务记录原身份，未知 hash 失败关闭；最终提交及同 Tag PostgreSQL 回归通过。生产尚未执行新迁移。详细证据与人工切换边界见 [v0.2.18 发布交接](RELEASE_V0_2_18_52T_1_CN.md)。


最新生产事实以第 0.18 节链接的 2026-12-08 只读交接为准；第 0 节其余版本和容器快照均为各自日期的历史证据。历史 v0.2.15 发布交接见 [v0.2.15-52t.1 发布记录](RELEASE_V0_2_15_52T_1_CN.md)；[2026-07-31 积分激活与后续候选交接](PRODUCTION_DEPLOYMENT_20260731_CN.md) 和 [2026-07-30 v0.1.168 候选与积分系统生产记录](PRODUCTION_DEPLOYMENT_20260730_CN.md) 只保留分日期的历史证据。后续排障不得把历史文档中的旧积分镜像、disabled policy 或迁移数量当成现状。

## 0. 生产事实索引与历史快照（每条以所标日期为准）

> 除 `0.18` 外，本节所有带日期的 `0.x` 条目均为历史快照；其中“当前/本轮”等措辞只描述该条目标注日期的情况，不代表现行媒体实现或当前生产状态。

### 0.18 2026-12-08 v0.2.28 候选与生产只读快照

- 当前只读快照及准确运行版本、容器状态、旧私有 media hold/task 聚合和候选门禁见 [`v0.2.28 升级交接`](RELEASE_V0_2_28_52T_1_CN.md)。该快照不是持续状态保证；操作前重新核验。
- v0.2.28 候选的现行媒体行为以官方实现为准。独立画布工作台使用官方同步 `/v1/images/generations` 和 `/v1/images/edits`，不依赖对象存储；其他调用方只有在明确启用官方异步图片接口时才需配置对象存储。
- 非官方 OpenAI 通用视频模型适配已停用；视频请求只按官方路由、分组/模型准入与官方计费语义处理。候选不创建私有媒体冻结，不运行私有任务清算 worker，不生成 `video.52token.org` 签名图片/视频 URL。已有 Nginx/Worker 生产配置未由本轮修改，不能据此推定应用仍使用该代理。
- 保留积分/签到、首字 Token/TTFT、Codex 响应头单值 48 KiB 保护、KeyingPay V2、首页/帮助和提链退役隔离。本轮只交付 Sub2API 镜像，由维护者手动替换；积分、工作台、数据库、Redis、Nginx不随之替换。

### 0.17 历史快照：2026-10-24 v0.2.18 已发布并缓存；当时生产仍 v0.2.15

- PR #17 已合入；最终 PR HEAD `1f2b4158bc3c7874b860d47f4cc18ccf3d10b400` 的 CI `40056021267` 和安全扫描 `40056021225` 全通过，精确 Tag Release `40056966532` 18/18 jobs成功。发布源码、Tag peeled commit、双平台 OCI revision 为 `d16c14b135fe8de25ce73850db51040c1cd8d679`，annotated Tag object `7b92303550f0b645a545f5a2e0a7771fe1396cdd`。实际 GoReleaser `v2.19.0`，full五平台归档和双架构GHCR已发布/回读；详细资产及平台digest见 [本轮交接](RELEASE_V0_2_18_52T_1_CN.md)。
- 北京时间 `2026-10-24 11:30:30–11:31:06`（UTC `03:30:30–03:31:06Z`）仅拉取 `ghcr.io/hxly520/sub2api:0.2.18-52t.1`。index `sha256:5a3abb7da355d5e9df8bf203aca79e84c53e5d6215720034580f01160bc262fc`、amd64 image ID `sha256:349f72bd5cf69d4f139412ac95cdc662fd7cb93cc52d571bf428800bee402101`、OCI revision/version/source与本地证据一致；无网络、只读、无挂载、覆盖entrypoint的 `-version` 和 `pg_dump --version` 冒烟成功。没有启动候选默认业务或连接数据库。
- 前后五容器ID、镜像、启动时间、运行/健康状态和重启数严格相同。生产仍 `ghcr.io/hxly520/sub2api:0.2.15-52t.1`，容器 `675cf9c85293...`，`2026-10-17T00:46:30.410334515Z` 启动，healthy、restart `0`；image ID仍 `sha256:2f65c62b25a968962085826d44dfe7f5f410e32febf09e1e461654be363313fa`。积分既有restart `1` 未变；工作台无healthcheck（运行中，不宣称healthy）；PostgreSQL17.8和Redis8未变。
- 用户确认取消Sub2API提链及独立额度卡中心。发布源码/路由/前端/专用计费已移除，194原文件/checksum留审计且runner精确跳过；旧Key和非用户资金媒体hold失败关闭，不扣退普通余额。先前只读数据库审计为旧Key17个（1 depleted/quota_exhausted，16 refunded/disabled），无active、储备合计0、无独立额度卡资金媒体hold；生产旧开关仍 enabled=true / development_mode=false。缓存不应用新代码或改开关，不能称生产旧入口已停用。
- 194原checksum匹配；新增官方242_group_i18n至246五项尚未应用生产。用户明确保留生图开关true/false，新runner仅对246精确文件名/hash保留配置，首次同事务记录原身份，不执行开启SQL；原SQL/checksum不改，未知hash失败关闭。最终提交及同Tag PostgreSQL回归通过；生产迁移/开关实际效果待人工切换后另验，不把隔离回归视作生产执行。
- 缓存前根盘34GiB、已用约18GiB、可用约14GiB。首次只读预检因工作台缺Health字段停止、未pull；仅修正本地可选字段采集模板后完成缓存，未放宽其他门禁。原始脱敏证据保存在仓库外 `output/upgrade-plans/v218-release-*`、`v218-server-cache-precheck-failure.json`、`v218-server-cache-evidence.json`；不保存凭据。
- 未执行Compose、生产替换/重启、迁移或数据写入，未修改Nginx、Redis、其他容器及宿主首页/帮助静态文件。新版本生产业务验收尚未进行；维护者备份后手工仅切换sub2api，再验收健康、登录、普通Key/流式usage、长上下文计费、可盈支付、积分、媒体/视频及退役Key失败关闭。本发布仍为 `image-update-required`，不用后台热更新代替人工Compose。

### 0.0 历史补充快照（2026-08-02/08-27，非当前运行态）

> 以下提链开放、Nginx、迁移、资金和容器快照只留历史证据；“当前”仅代表其日期，不覆盖上方2026-10-24核验，不执行恢复旧产品的操作。生产旧入口/开关未因发布或缓存而停用，效果须在人工切换后另验。
- 切换前只读快照：Sub2API 运行 `ghcr.io/hxly520/sub2api:0.1.176-52t.1`；当时拉取 `.4` 候选前后容器均为 `678a3b17cdb6...`、healthy、restart count `0`，旧 image ID `sha256:70b83c7356782ea58ffb4e9343d4c2f380b27afe154e5424f70f8841b957b042`、启动时间 `2026-08-27T12:57:44.952658064Z` 均未变化。该快照已由 0.13 的实际运行态记录覆盖。官方网关语义与长上下文计费修复随 `v0.1.183-52t.4` 构建、发布并拉入服务器缓存；失败候选 `.3` 没有 Release 或镜像。宿主首页和帮助中心仍是独立静态资产，镜像切换不会自动更新它们。
- 积分服务运行 `ghcr.io/hxly520/sub2api-points:0.1.169-b64a0110ab2c`，revision `b64a0110ab2cb0fcf247b94be8f743ac770e8475`，容器 `85b668577d27...`，healthy、restart count `0`。registry digest、image ID、archive SHA256 分别为 `sha256:37949edae511fdd80533d4028dab137e44df4acd0a5797549cf432c25eaaafd2`、`sha256:f0d76d2b57d44eb4b4967e84b5bd55ff92290c2b364aa0a051f83ea0a1de8deb`、`592bfe5bbeff6127332c081b776613c9cf9670af3043b208d13d11c787293e26`。该镜像继承 `fc7ea1fe59c0` 的冲正净额修复并增加双精确父 Origin。
- 积分中心与签到门禁均为全体模式：`POINTS_USER_ACCESS_MODE=all`、`POINTS_USER_PREVIEW_IDS=`、`POINTS_CHECKIN_ACCESS_MODE=all`、`POINTS_CHECKIN_PREVIEW_IDS=`。当前 policy v7 于 `2026-08-02` 生效，按昨日原始成功余额消费使用 `1%-5% / 2%-5% / 3%-5% / 4%-5%` 四档，最低消费 `1 U`、每日一次、三个金额 cap 为 `NULL`；原 v5 保持不可变并于 `2026-08-03` 接管。
- 用户 1 原 `3.08 U` 已通过 reversal `12c061b4-380c-5119-8aec-26a500ef6590` 真正扣回并标记 `reversed`；新 grant `7d779e12-d5dd-4f09-a944-ff0eac93cf18` 按 `[50,100) U` 的 `3%-5%` 档实发 `3.11 U` 且为 `settled`。真实用户接口的今日赠送和累计赠送均为净 `3.11 U`，旧记录仅作为已冲正审计保留。
- `fc7ea1fe59c0` 把展示净额与资金预留分开：展示只统计已到账且未冲正 grant，限次和安全 cap 仍统计已接受签到的预留金额。达标非用户 1 已验收为可签到，未达 `1 U` 用户不可签到；`401`、CSRF `403`、每日次数和幂等边界继续生效。
- 最新恢复点为 `/home/api/backups/points-dual-origin-20260802-123509`；dump `104,197,299` 字节、SHA256 `6b0263241fc0d2f7596b0c98a7d1f7966de40d7c928523f5589dd313099e1e18`、catalog `1,294` 行。目录同时保存切换前 Compose/env、四容器 inspect、资金基线和最终验收；回滚时恢复其中 Compose/env 并只 force-recreate `points-system`。
- 最终 nonterminal/failed grant 为 0；Sub2API、PostgreSQL、Redis 的容器 ID和启动时间未因积分发布变化，Nginx 为 active。
- 当前 `https://api.52token.org/points` 与 `https://52token.org/points` 都是有效父页面。生产以 `POINTS_EMBED_PARENT_ORIGIN=https://api.52token.org` 保留 Logo 主来源，并以 `POINTS_EMBED_PARENT_ORIGINS=https://52token.org` 增加第二精确父 Origin；CSP 和 ready/theme 消息只使用合并后的有限列表，不允许通配符。只配置其中一个会使另一个父站超时显示“积分中心暂时未就绪”。
- 用户 1 已在 `390x844` 移动视口从根域完成真实 iframe 验收：无未就绪遮罩、资源和用户 API 全部成功、`clientWidth=scrollWidth=367` 且无控制台 WARN/ERROR。两个父站 `/points` 均为 `200`，积分 CSP 同时精确允许两个 Origin；后续任一父域、Nginx 或前端入口变更都必须重复桌面和移动验收。

### 0.15 2026-10-10 运行态与 v0.2.15 候选边界

- SSH 只读核验：`sub2api` 运行 `ghcr.io/hxly520/sub2api:0.2.11-52t.3`，容器 `7d25401938d7309bfd05e0223203e84f5b284e79a7684d73abbec486b239120d`，启动 `2026-09-30T14:37:29.03656502Z`、healthy、restart count `0`。
- 当前 image ID `sha256:41bf83907718fe708d41578fc632c54fb56f373e6262b2ad99ccc2ba4dd5d906`，manifest digest `sha256:100f8eb357fb2bddba42fb7d3f6fa1e7cc50160180bc5b92f93006b852928d83`；根盘 34G、已用 18G、可用约 15G。
- 工作台保持 `infinite-canvas:v0.16.0-52t.1`，积分保持 `sub2api-points:0.1.169-b64a0110ab2c`，PostgreSQL `17.8-alpine`、Redis `8-alpine`。此前各日期功能/配置快照是历史证据，本次未重测或改变它们的生产配置。
- 仅为 Sub2API 构建官方 v0.2.15 的私有兼容镜像 `0.2.15-52t.1`，原发布流程不变；候选测试、Release、GHCR 和服务器缓存均已完成，证据见发布记录；生产切换仍等待维护者人工操作。
- 原有私有迁移与已应用官方 238b/239/240 共 13 项 checksum 在本次只读检查中一致；新增双 241 和 242 尚未应用生产。checksum 以 `strings.TrimSpace` 的 UTF-8 内容计算，不能直接用文件原始字节。
- Compose 目录 `/home/api/sub2api-deploy`；只缓存成功镜像，维护者自行修改 image 并执行单服务 `up -d --no-deps sub2api`，本任务不切换容器、不手动迁移、不改 Nginx/数据库/Redis。

### 0.16 2026-10-10 v0.2.15-52t.1 已发布并缓存

- PR #16、CI/安全与精确 Tag Release run `38060183370` 全部通过。main 发布源码、Tag peeled commit 与双架构 revision 均 `8afa8d339eec95607ccca76386813e1874b53159`。
- `ghcr.io/hxly520/sub2api:0.2.15-52t.1` 已拉到服务器；manifest `sha256:bd08b5ba2f5c6ca527fff280c4b3b27bb93d4415a1f24f70a96172628f1ca948`、amd64 image ID `sha256:2f65c62b25a968962085826d44dfe7f5f410e32febf09e1e461654be363313fa`，创建 `2026-10-10T14:57:06.376720263Z`，版本及 pg_dump 18.6 无网络冒烟通过。
- 拉取前后 5 个既有容器的 ID/镜像/启动时间/状态/重启数完全一致。生产 Sub2API 仍 `0.2.11-52t.3`、healthy、restart count 0；积分、工作台、PostgreSQL、Redis 未替换。未编辑 Compose/Nginx 或生产数据，新增迁移未应用生产。
- Compose 旧命令 `/usr/local/bin/docker-compose` 为 v2.27.1，可在 `/home/api/sub2api-deploy` 使用。维护者备份后修改唯一 `sub2api` image 并单服务更新；完整检查及回滚边界见 [发布交接](RELEASE_V0_2_15_52T_1_CN.md)。

### 0.14 2026-09-17 v0.2.5-52t.1 发布与服务器缓存

- 官方基线为 `v0.2.5` peeled commit `86f93c28ee34cc74b629dafb748bd5ac5ca8c5ea`；私有 PR `#13` 已合入 `main`，最终 merge commit、annotated Tag peeled commit 与双平台 OCI revision 均为 `58d2b2f85f34fc11c103437b21945dae248ffe2a`。仅额外回移官方 `611c30f04` 的 grpc `v1.83.2` 安全修复，未混入官方 tag 后的其他未发布功能。
- Release run `35237673572` 的质量、安全、积分 PostgreSQL、macOS、前端、lint、unit/integration 和 GoReleaser 门禁全部通过。Release `v0.2.5-52t.1` 已发布，归档 digest 与 `checksums.txt` 一致。
- 不可变镜像为 `ghcr.io/hxly520/sub2api:0.2.5-52t.1`；多架构 manifest digest 为 `sha256:c6c6f534fa1aa6d2e396961b0351e3ee95c2bc549fb2da5b3b878653498d1f26`，amd64/arm64 manifest 分别为 `sha256:10502066ddb8880fde154cd026e265800c2207aafe3af19c5281609fab05ab1d`、`sha256:5487351ede4bc029d7e6efc2dc3f044d228b425252728f91a3014e2b2c968b05`。
- 服务器只执行 `docker pull ghcr.io/hxly520/sub2api:0.2.5-52t.1`。缓存的 amd64 image ID 为 `sha256:d674f0ceca50015dd69787312bc01664696e1a2f786b107dd18301884af6cb9b`，RepoDigest 与多架构 manifest 一致，OCI revision 为 `58d2b2f85f34fc11c103437b21945dae248ffe2a`，创建时间为 `2026-09-17T15:26:39.538188747Z`。
- 拉取前后，运行中 Sub2API 始终为容器 `c3458bdc8ce1...`、镜像 `ghcr.io/hxly520/sub2api:0.2.1-52t.3`、image ID `sha256:4da29aaf61487f94747ab2865ab5aaf2c23ead8ae0a28daf6764456510af12b6`、启动时间 `2026-09-07T23:35:28.690785751Z`、healthy、restart count `0`。积分、生图工作台、PostgreSQL、Redis 的容器 ID、镜像和运行状态也保持不变；未执行 Compose、容器替换、重启、迁移或配置修改。
- 本候选固定为 `image-update-required`，后台在线热更新不适用。数据库备份、Compose 回滚点、维护者人工切换及切换后的健康、登录、API、积分、媒体/视频、首页/帮助页冒烟均为 `pending`。

### 0.13 2026-08-28 新版本切换与 GPT-5.6 长上下文计费复核

- 维护者已于 `2026-08-28 07:26:27 +08` 手工切换 Sub2API；当前容器 ID `8b066dc5dc95`，镜像 `ghcr.io/hxly520/sub2api:0.1.183-52t.4`，OCI revision `b21d92c5`，RepoDigest/manifest 为 `sha256:02ae7c6248110ddb862358701fb912202da9429ec5a535a8918c1a9bf7bf95bf`，状态 `healthy`，restart count `0`。本次核验只读，不修改数据库、配置或容器。
- 截至 `2026-08-28 07:59:56 +08`，新容器启动后 `gpt-5.6-sol` 共 `138` 条使用记录，其中上下文（未缓存输入 + cache write + cache read）严格大于 `272000` 的 `8` 条，`long_context_billing_applied=true` 为 `8` 条，漏标记 `0` 条；阈值以下记录保持基础价格。8 条越线记录对应 `8` 个不同 `request_id`，每个在 `usage_billing_dedup` 中恰有 `1` 条，未发现重复计费键。
- 最新越线记录 `usage_logs.id=616232`：上下文 `304631`；输入 `300791` 按基础价 `2x` 计 `3.007910`，缓存读取 `3840` 按基础价 `2x` 计 `0.003840`，输出 `2752` 按基础价 `1.5x` 计 `0.123840`，总费用 `3.135590`；分组倍率 `0.25x` 只在总费用上应用一次，实际扣费 `0.7838975`，标记为 `true`。
- 当前承载流量的账号长上下文开关为 `true`，分组 `33` 开关为 `true`；渠道 `1` 的 GPT-5.6 显式价格为空，因此本次实际账单使用官方长上下文阶梯。切换后日志未发现长上下文或计费 `ERROR/FATAL`。
- 本节只证明新版本切换后的新请求；旧版本历史账单未自动回写，历史补账需另行对账和审批。

### 0.1 2026-08-02 服务器空间只读盘点

`2026-08-02 13:32 CST` 对生产主机执行只读空间、Compose 引用、运行容器、镜像、日志和备份盘点；未删除文件、未执行 Docker prune、未修改数据库或配置，也未重启任何服务。

- 根文件系统为 34 GiB，已用约 11 GiB（33%），可用约 22 GiB，当前不存在容量告警。
- `/home/api` 共约 4.25 GiB：`sub2api-deploy` 约 2.82 GiB、`sub2api-points` 约 627 MiB、顶层 `backups` 约 588 MiB、顶层 `releases` 约 244 MiB。
- `sub2api-deploy` 的主要有效数据为 PostgreSQL 约 1.50 GiB、Sub2API `data` 约 98 MiB 和 Redis 数据约 432 KiB；这三处均被运行容器 bind mount，禁止直接删除。当前 Sub2API 主日志约 75 MiB，历史压缩应用日志约 23 MiB。
- Docker 数据根约 1.44 GiB。共有 17 个镜像、5 个运行镜像、无 dangling 镜像、无本地 volume、build cache 为 0；Docker 报告 923.7 MB 未使用镜像空间。当前运行引用仍为 Sub2API `1a4a690dd999`、积分 `b64a0110ab2c`、`infinite-canvas` `sha-24f7826`、PostgreSQL 17.8 和 Redis 8。
- Docker `json-file` 日志合计约 18.8 MiB；只有积分容器设置 `10m x 3` 轮转，Sub2API、PostgreSQL、Redis 和工作台仍未设置 Docker 日志上限。宿主 journal 约 409.6 MiB，Nginx 日志约 13.3 MiB且已有轮转。

清理必须按以下边界执行，不能把“占空间”等同于“无用”：

| 分类 | 内容 | 预计释放 | 条件 |
| --- | --- | ---: | --- |
| 可直接清理 | 无配置/容器引用的旧 `/home/api/releases` 两个 `e8d73f3e6655` 归档、`sub2api-cachecompat` 的 v0.1.139/v0.1.142 遗留、积分 `incoming/28e760bc8c6d`、`image-reference-tests`、空 `ui-reference-20260731` 和 `.incomplete` 目录 | 约 403 MiB | 删除前再次核对路径和当前引用；这些文件不属于当前或指定回滚版本 |
| 保留当前及一个回滚版本后可清理 | 旧 Sub2API/积分镜像 tar 约 977 MiB；早期数据库备份与旧运行基底约 778 MiB | 约 1.72 GiB | 至少保留下述四个镜像归档和两个完整恢复点；旧数据库备份应先转存到服务器外并校验 SHA256/目录清单 |
| Docker 显式清理 | 除当前与下述回滚镜像外的已停止版本镜像 | 最多约 923.7 MB | 按精确 tag/image ID 删除；禁止使用 `docker image prune -a` 或 `docker system prune -a`，它们会同时删除未运行的回滚镜像 |
| 条件清理 | `/home/api/sub2api-deploy/images` 旧工作台源码约 3 MiB | 约 3 MiB | 活动 Nginx 配置仍保留该 `root` 指令；先备份并移除残留指令、`nginx -t` 和平滑 reload 后再删。真实工作台仍由 15731 `infinite-canvas` 容器提供 |
| 可选系统清理 | APT 包归档约 250 MiB；journal 超出最终保留上限的历史段；约 23 MiB 压缩应用旧日志 | 取决于保留策略 | 不属于 Sub2API 发布物；先确定审计和故障排查保留周期，不得截断活动日志 |

执行任何发布物或备份清理时必须保留：

1. 当前 Sub2API 归档 `/home/api/sub2api-deploy/releases/sub2api-0.1.169-1a4a690dd999-linux-amd64.tar`，回滚归档 `/home/api/sub2api-deploy/image-archives/sub2api-0.1.169-f79803bb73d6-linux-amd64.tar`。
2. 当前积分归档 `/home/api/sub2api-points/releases/sub2api-points-0.1.169-b64a0110ab2c-linux-amd64.tar`，回滚归档 `/home/api/sub2api-points/releases/sub2api-points-0.1.169-fc7ea1fe59c0-linux-amd64.tar`。
3. 最新完整恢复点 `/home/api/backups/points-dual-origin-20260802-123509` 和前一恢复点 `/home/api/backups/points-all-checkin-20260802-103531`。在服务器外备份尚未验证前，不应删除其他数据库 dump。
4. 运行中的 `postgres_data`、`redis_data`、Sub2API `data`、当前 Compose/env、Nginx 配置和证书。任何情况下都不得手工删除 `/var/lib/docker/overlay2` 或容器日志路径。

上述文件层清理上限约 2.11 GiB；再显式清理废弃 Docker 镜像后总计约 3 GiB。由于当前磁盘仍有约 22 GiB 可用，本次只记录清单，实际删除应作为单独变更执行并在前后复核 `df`、运行容器 ID、健康状态和回滚文件 SHA256。

### 0.2 2026-08-02 残留备份清理执行

维护者随后明确授权只删除上述残留备份和发布归档，不允许清理 Docker 镜像、日志、数据库/Redis/Sub2API 运行数据、Nginx 配置或旧 `images` 目录。执行前后均按精确路径和保留白名单校验，未使用通配符或任何 prune 命令。

- 删除门禁精确命中 37 个旧归档/备份路径，删除前占用 `2,220,195,840` 字节（约 2.07 GiB）。净文件系统占用从 `11,121,172,480` 降至 `8,901,169,152` 字节，可用空间从 `22,875,725,824` 增至 `25,095,729,152` 字节，根盘使用率由 33% 降至 27%；净释放 `2,220,003,328` 字节，差量与操作期间活动日志/数据库写入有关。
- 当前 Sub2API `1a4a690dd999`、回滚 `f79803bb73d6`、当前积分 `b64a0110ab2c`、回滚 `fc7ea1fe59c0` 四个归档在删除前后均通过已记录 SHA256 校验。
- 只保留 `/home/api/backups/points-dual-origin-20260802-123509` 与 `/home/api/backups/points-all-checkin-20260802-103531` 两个完整恢复点；两份 dump 在删除前后通过 SHA256，删除前另通过 `pg_restore -l` 目录可读性检查。
- Docker 仍为 17 个镜像、5 个活动镜像、0 本地 volume、0 build cache；未删除任何 daemon 镜像，923.7 MB 的未使用镜像空间仍保留。
- Sub2API、积分服务、PostgreSQL、Redis 和 `infinite-canvas` 容器 ID、镜像和启动时间未变化，restart count 均为 0。Sub2API `/health`、积分 `/healthz` 和工作台根路径均返回 200，PostgreSQL `pg_isready`、Redis PING 和 `nginx -t` 通过；Nginx PID 仍为 `1814246`，未 reload。
- `postgres_data`、`redis_data`、Sub2API `data`、旧 `images`、`image-reference-tests` 和 `ui-reference-20260731` 均确认仍在原路径。空的发布/传入目录继续保留，未扩大删除范围。

### 0.3 2026-08-07 提链/额度卡开发候选边界（历史，仅审计）

- 提链/额度卡中心已形成默认关闭的开发候选镜像，镜像已载入生产服务器缓存并启用专用 Nginx 入口；运行中的 Sub2API 尚未切换候选容器，迁移仍未执行。生产第 0 节所列 Sub2API、积分服务、容器和迁移事实除本节明确记录的 Nginx 平滑 reload 外不因该候选改变。
- 产品与资金契约见 已停用的提链/额度卡历史契约（仅审计）。候选使用同一 Sub2API 进程和数据库，复用真实 `users.balance`、`groups`、`api_keys`、网关定价与 `usage_logs`；公共页面计划使用 `https://key.52token.org`，API Base 计划使用 `https://api.52token.org/v1`。
- 候选默认 `link_cards_enabled=false`、开发模式开启且名单仅用户 ID `1`；管理员控制台受管理员认证保护。该默认值只是开发门禁，不是生产已验证状态，也不得据此推断用户 `1` 当前生产可访问。
- `194_link_cards.sql` 仍是未应用候选迁移。当前生产 `public.schema_migrations` 仍以第 5 节已核验基线为准；在共享或生产数据库首次应用 `194` 前，必须完成数据库备份、隔离迁移、标准 Key 零回归、文本后扣超额完整入账、欠费禁用、媒体并发额度预留、退款在途收口和旧镜像回滚审查。
- `2026-08-07` 本地已完成后端 `-tags=unit ./internal/...` 全量测试（并补齐既有 points `/auth/me` 契约字段）、提链定向 Go vet、Ent/Wire 重新生成、迁移测试、前端完整 Vitest、Vue TypeScript 检查和前端生产构建；覆盖原生分组交集、专属倍率覆盖、专属分组运行时撤权、发行/当前倍率换算、欠费充值自动恢复和普通 Key 隔离。`0.06x`、`0.07x`、`0.08x`、`0.09x` 的双向换算矩阵固定向上取一位小数，内部结算倍率不低于当前原生倍率。该记录不代表迁移或生产验收完成。
- 私有 `main` 提交 `71dff449192f982008bc333940636827a9f88786` 已由 Cachecompat Image [run 31174082161](https://github.com/hxly520/sub2api/actions/runs/31174082161) 构建、容器内 `-version` 冒烟并发布。不可变镜像为 `ghcr.io/hxly520/sub2api:0.1.169-71dff449192f`，registry digest 为 `sha256:9790db6362f924bbc55770e6f8b2f51b15559ad176708a589e0ad500503e5551`，OCI 创建时间为 `2026-08-07T11:32:42.3618001Z`；`latest` 与 DockerHub 均未发布。工作流同时刷新了可变标签 `0.1.169`，部署和回滚只能使用前述 commit 不可变标签或 digest。
- 本地回读归档位于仓库外 `C:\Users\Mr.O\Documents\sub2api\_build\image-71dff449192f\sub2api-0.1.169-71dff449192f-linux-amd64.tar`，大小 `42,720,256` bytes，SHA256 为 `1be64c1bd42b294cf690c2c5d9038a72c9d3ee0bee628316e3e370a5e2ecbeb4`。同一归档已上传为 `/home/api/sub2api-deploy/image-archives/sub2api-0.1.169-71dff449192f-linux-amd64.tar`，远端 SHA256 完全一致、权限 `0600 root:root`；`docker load` 后候选 image ID 为 `sha256:5e449fa9c3927f2f9f3d22c678d117285c7fc873db1e68670f89cd84c0050217`，OCI revision 与创建时间分别为完整 `71dff449192f982008bc333940636827a9f88786` 和 `2026-08-07T11:32:42.3618001Z`，远程 `-version` 冒烟通过。
- `key.52token.org` 的 Cloudflare DNS/HTTPS 映射已经生效。服务器备份位于 `/home/api/sub2api-deploy/backups/link-card-nginx-20260807-203936`；`/etc/nginx/conf.d/key.52token.org.conf` 与 `/etc/nginx/snippets/sub2api-key-proxy.inc` 的 SHA256 分别为 `4f1b063b932f6c8c5ee0d8661c2ee09b3bc30e451c0405ec8d0d46ba258e816a`、`ccccec93f3dc82d4386a321fc3f6077c30d3cd2a6355d965d743859e20931f32`，与仓库模板一致。`nginx -t`、平滑 reload、源站和 CF 外部检查通过：`/` 返回 `302 /card`、`/card=200`、`/health=404`、未知路径 `404`；Nginx 仍为 PID `1814246`、restart `0`。
- Nginx 与镜像缓存操作前后，运行中的 Sub2API 始终为容器 `69a710a1ad0c`、镜像 `ghcr.io/hxly520/sub2api:0.1.169-1a4a690dd999`、healthy；Compose 未修改，未执行 `up`。数据库只读核对确认 `public.schema_migrations` 中 `194_link_cards.sql` 计数为 `0`，`public.api_keys.key_type` 列计数为 `0`，因此候选迁移尚未提前应用。
- `2026-08-07` 需求再次确认文本请求完全沿用 Sub2API 后扣：准入时可用额度必须严格大于零，提链 `quota=0` 不代表不限额；最后一笔和已经准入的并发请求允许形成欠费。候选按完整实际费用增加 `quota_used`，结算后标记 `depleted` 并拒绝后续请求，禁止把费用截断成剩余额度。欠费充值只有覆盖已用额度和在途预留且仍有正余额后才恢复；媒体与批量生图仍保持请求前预留。该行为仍需在维护者手工切换候选后用用户 `1` 做最小金额逐笔对账。
- 最终代码提交 `daa7cb3fb4601a9f5d6bbf38b7c6f225c3c98676` 进一步固定提链零额度失败关闭和欠费卡不能通过管理员解冻恢复。GitHub CI [run 31190916794](https://github.com/hxly520/sub2api/actions/runs/31190916794) 全绿，包含后端 unit、golangci-lint、前端、积分 PostgreSQL 事务测试及 Sub2API 完整 PostgreSQL/Redis integration；并发用例验证两笔已准入请求均按完整实际费用入账、欠费状态生效且重复结算幂等。
- Cachecompat Image [run 31192125427](https://github.com/hxly520/sub2api/actions/runs/31192125427) 已完成构建、容器内 `-version` 冒烟和 GHCR 发布；DockerHub 步骤按未配置状态跳过，`latest` 未发布。不可变镜像为 `ghcr.io/hxly520/sub2api:0.1.169-daa7cb3fb460`，registry digest 为 `sha256:5d0a2b7f1ccf2d46fc22b96d7d4a25dd450b3db8c5a98f21d44df40ea26a0626`，OCI 创建时间为 `2026-08-07T15:24:09.72663139Z`。
- 本地回读归档为仓库外 `C:\Users\Mr.O\Documents\sub2api\_build\image-daa7cb3fb460\sub2api-0.1.169-daa7cb3fb460-linux-amd64.tar`，大小 `42,721,280` bytes，SHA256 `67c01a16d37be0c0d17403138dafe6eaa02efc4fb788c19e6add6afdf955b13e`，并通过 `crane validate`。同一归档已上传至 `/home/api/sub2api-deploy/image-archives/sub2api-0.1.169-daa7cb3fb460-linux-amd64.tar`，远端大小和 SHA256 一致、权限 `0600 root:root`；`docker load` 后 image ID 为 `sha256:740d156c1740a4965641cd38ec3ecfefa0d189bc7aea7184b9263509658c2edf`，OCI revision 与容器内 `-version` 均为完整 `daa7cb3fb4601a9f5d6bbf38b7c6f225c3c98676`。
- 镜像载入后未执行 Compose、未启动候选、未触发迁移。运行中的 Sub2API 仍为容器 `69a710a1ad0c...`、镜像 `0.1.169-1a4a690dd999`、healthy、restart count `0`、原启动时间不变；积分、PostgreSQL、Redis 和工作台容器也未变化。数据库只读复核仍为 `194_link_cards.sql=0`、`api_keys.key_type=0`；`key.52token.org` 为 `/ -> 302 /card`、`/card=200`、`/health=404`、未知路径 `404`。
- 自动 PostgreSQL 资金竞态测试已经完成；在用户 `1` 最小金额逐笔对账、非名单服务端拒绝和三端桌面/移动真实验收前，仍不得应用生产迁移、切换生产容器或开启全体功能。
- 候选构建仍按现有边界只把 Sub2API 镜像上传、导入或缓存到服务器，由维护者手工切换；自动化不得替换运行容器、执行生产迁移、修改 Nginx 或开启 `link_cards_enabled`。

### 0.4 2026-08-08 提链候选与用户 1 真实验收（历史，仅审计）

- 当前运行 Sub2API 为 `ghcr.io/hxly520/sub2api:0.1.169-daa7cb3fb460`，容器 `157eaffa7973`，healthy，restart `0`；PostgreSQL、Redis、积分服务和生图工作台均未因本次操作重启或替换。
- UI 修复提交 `b3e230220a9dd023d133b4184a0c0a164ea95d51` 已通过 GitHub CI；候选镜像 `ghcr.io/hxly520/sub2api:0.1.169-b3e230220a9d`、GHCR digest `sha256:39baee21d5cfb259d5d903f5a8d54678b58a87345798539bb8a0246681110f81` 已由 GitHub 构建并只载入服务器缓存。归档路径、SHA256 与验收证据见 [`LINK_CARDS_ACCEPTANCE_20260808_CN.md`](LINK_CARDS_ACCEPTANCE_20260808_CN.md)。
- 用户 1 使用 `0.08x` 分组 ID `9` 完成提链 Key 创建、幂等重放、公共激活、`/v1/models` `200` 鉴权冒烟、充值、冻结/解冻、管理员退款和未激活用户退款。提链账本净 `creator_balance_delta=0`，活动提链 Key 为 `0`；临时分组授权已撤销，标准 Key 未受影响。
- `link_cards_enabled=false`、开发模式和名单 `[1]` 保持不变。候选镜像不得由自动化替换运行容器；维护者手动切换前继续保留全局关闭和审计记录。

### 0.5 2026-08-08 维护者手工切换后的只读验收

- 维护者已手工把 Sub2API 切换为 `ghcr.io/hxly520/sub2api:0.1.169-b3e230220a9d`。运行容器为 `d028e112b509...`，OCI revision 为完整提交 `b3e230220a9dd023d133b4184a0c0a164ea95d51`，启动时间为 `2026-08-08 06:43:51 CST`；复核时为 running、healthy、restart count `0`，本机 `/health=200`。PostgreSQL、Redis、积分服务和生图工作台没有随本次 Sub2API 切换而替换或重启。
- `194_link_cards.sql` 已进入生产，checksum 固定为 `7a40799ddd3379acda1a3f704f110d81278a8d38705cd965325880996a8d23b4`，应用时间为 `2026-08-08 00:27:33 CST`。后续只能追加迁移，禁止修改、重命名或删除该文件。
- 只读资金复核：标准 Key 为 `152` 个 active；提链测试 Key 为 `3` 个且全部 `refunded`，活动提链 Key 为 `0`，授权分组为 `0`。操作记录共 `9` 条；资金账本为 `issue=3`、`recharge=1`、`refund=3`，`creator_balance_delta` 合计为 `0`，用户 1 的 `frozen_balance=0`。测试卡和不可变流水继续保留作审计证据。
- 运行配置保持 `link_cards_enabled=false`、`link_cards_development_mode=true`、开发名单 `[1]`、默认并发 `5`、RPM `0`、批量上限 `100`、公共地址 `https://key.52token.org`、API Base `https://api.52token.org/v1`。没有开放全体用户，也没有恢复 0.08x 临时授权。
- 使用服务器内临时、未持久化的只读会话复核接口：用户 1 的 `/auth/me`、提链 access/settings/groups/cards 和管理员 settings/groups/cards 均返回 `200`；用户 1 access 为 `allowed=true`，用户 2 access 为 `allowed=false`，用户 2 直接访问 settings/groups/cards 均以 `404 LINK_CARDS_NOT_AVAILABLE` 失败关闭。未认证用户与管理员接口返回 `401`，无公共会话访问 `/me`、`/usage` 也返回 `401`。
- 公共入口保持 `/ -> 302 /card`，`/card`、`/link-card`、`/quota-card` 均为 `200`，`/health=404`。浏览器实测默认页只显示完整 Key 输入和“验证并激活”；桌面 1280px 与移动 390px 的 `documentElement.scrollWidth` 均等于视口宽度，输入和按钮完整显示、无横向溢出。
- 前端复核 `LinkCardsView` 与 `LinkCardsConsoleView` 共 `6/6` 个 Vitest 用例通过，`vue-tsc --noEmit` 通过；用户页继续由标准 `AppLayout` 承载，不再隐藏 Sub2API 左侧导航。切换后日志共检查 3,384 行，未发现 panic/fatal、提链错误或迁移错误。
- 日志中另有 `gpt-5.6`、`gpt-5.6-luna` 的 `no available accounts supporting model (... channel pricing restriction)` 503，同时其他请求仍有 200 成功记录；这是上游账号池/渠道定价可用性问题，不是本次镜像、迁移或提链资金链路异常，应按账号池单独排查。

### 0.10 2026-08-13 v0.1.176 兼容候选只读交接

- 当前本地候选工作分支为 `codex/upgrade-v0.1.175-compat`，正在合入官方 `v0.1.176`；官方 annotated tag object 为 `14e6d7ee7bdb1e4cb6bc59129a7ee1dd1110c52a`，peeled commit 为 `e803e3851c0a7e222cfadeafad7b8636ab959d11`。合并冲突已解决但尚未形成最终 merge commit，不能视为生产版本，也未执行服务器替换、重启或迁移。
- 官方本轮新增 Grok 4.6/JWT 订阅档位、分组逐模型定价、长上下文阶梯开关和 `/x_search`；私有媒体路由、冻结/退款、积分、额度卡/提链、首页/帮助和容量错误精确重试均保留。新增迁移 `221_group_model_pricing.sql`，发布策略固定为 `image-update-required`，须由维护者备份数据库后用 Compose/GHCR 手工切换。
- 本地验证：后端 `go test ./... -count=1`、`go vet ./...`、golangci-lint 2.9.0、服务/协议/路由定向测试通过；积分系统 `go test ./... -count=1`、`go vet ./...` 通过；前端 lint、typecheck、生产 build 和关键 Vitest 66/66 通过。前端全量 Vitest 仍有既有 `AccountsView.selectAllResults.spec.ts` 异步 teardown 未处理 rejection，未发现 v0.1.176 合并引入的失败断言；最终 CI 仍为发布前置条件。

### 0.11 2026-08-26 GPT-5.6 长上下文计费只读复核与修复候选

- 生产 Sub2API 仍为 `ghcr.io/hxly520/sub2api:0.1.176-52t.1`，检查期间保持 healthy、未重启；未修改服务器、数据库、Redis、价格、账号、镜像或历史账单。
- 数据库分组 `20` 的 `long_context_pricing_enabled=true`。OpenAI 账号共 `68` 个，其中 `17` 个账号开关开启、`51` 个关闭；分组开关与账号开关按官方后续规则应为 OR，而生产镜像仍使用旧 AND 逻辑。
- API Key `15` 的 Redis 认证快照为 `version=20`，分组对象缺少 `long_context_pricing_enabled` 和 `model_pricing`。旧镜像每次回源仍生成相同残缺结构，约 300 秒 TTL 不能自愈；缓存还原后分组开关落为 `false`。
- `usage_logs.id=600134` 的普通输入 `16,169`、缓存读取 `281,344`，计费上下文合计 `297,513`，超过 `272,000`。实际仍按基础档记录 `total=0.227937`、`actual=0.02735244` 且 `long_context_billing_applied=false`；按当前官方 GPT-5.6 规则应为输入/缓存读取 `2x`、输出 `1.5x`，对应 `total=0.452664`、`actual=0.05431968`。近 7 天 `68,685` 条 GPT-5.6-sol 中有 `685` 条超过阈值且标志均为 false；约 `32.03` 的差额仅是只读审计估算，不能据此自动改账。
- 分组 `20` 的 `model_pricing` 为 SQL `NULL`，不存在会因 `v21` 快照恢复而重新生效的分组覆盖价。渠道逐模型价格 `id=711` 当前 flat 字段为空且区间数为 `0`；相关管理员审计表明 `2026-08-26 22:35-22:36 CST` 已把自定义价格清空。因此当前低计费不是分组/渠道高档或重复计费造成，而是官方内置长上下文倍率没有生效。
- 源码候选回移官方 `674570ca1` 和 `5b2a386ed` 的必要部分：认证快照双向保存分组长上下文/模型价格，私有版本提升为 `v21` 强制淘汰残缺 `v20`，并采用分组或账号任一开启的 OR 语义。渠道显式区间继续优先且不叠加官方倍率；未引入无关的 Fast/Flex 和后续价卡结构。
- 候选已通过认证快照 JSON 往返、`v20` 淘汰、四种开关组合、渠道区间不重复叠加，以及上述生产同型 token/缓存/倍率定向测试。新 Tag、CI、镜像、服务器缓存和生产人工切换均未执行；旧历史账单不会因新快照版本自动变化。

### 0.12 2026-08-27 v0.1.183 兼容候选交接

- 本地工作分支为 `codex/upgrade-v0.1.183-compat`，私有起点为 `ceb2326d740235852d9d81bbca6bee669a342130`，候选 `backend/cmd/server/VERSION=0.1.183-52t.4`。官方 `v0.1.183` annotated tag object 为 `c21fd3382a1c39fe491a96ac6780bac927327ae4`，peeled commit 为 `e8cb019fabf8b55199436229044cbf9aa7a82564`，merge-base 为官方 `v0.1.176` peeled commit `e803e3851c0a7e222cfadeafad7b8636ab959d11`。双父合并节点 `e973f23ad474586cb607b8c6b4b6a1fa5c60c60c` 已完成且父提交依次为私有起点和官方 peeled commit。失败候选 `v0.1.183-52t.3` Tag 指向 `aa6a0d05e5a17e355723672a6cddfd5de2d0dc92`，GitHub run `33103107425` 因 8 个旧二开未使用函数触发 lint 门禁而失败，未生成 Release 或 GHCR 镜像；`.4` annotated Tag 指向 `b21d92c5239a2aabd47d867e3b3bbb311d2b4272`，GitHub run `33105459243` 与 Release/GHCR 发布均已成功，生产切换仍待维护者完成。
- 官方插件出站传输、Kimi/Zhipu/DeepSeek 一等支持、复合分组、渠道监控配额模式、分组用量汇总、Codex 指纹种子、Fast/Flex、渠道倍率、分时段/仅工作日定价及 OpenAI Responses/WS/调度修复按官方实现优先。私有积分/签到、提链/额度卡、媒体冻结/核销、统一视频兼容、公开首页/帮助、私有更新源、跨协议终态和精确容量错误有界重试继续保留。
- API Key 认证快照继续使用私有 `v21`，保存分组长上下文开关与逐模型价格。长上下文按分组或账号任一开启的 OR 语义生效；渠道显式区间优先且不得叠加官方长上下文倍率。GPT-5.6 生产同型回归验证账号 `openai_long_context_billing_enabled=true`、分组开关关闭、渠道无显式区间价时，未缓存输入加 cache write/read 严格超过 `272000` 后三类输入费用 `2x`、输出 `1.5x`、分组倍率只乘一次、日志 `long_context_billing_applied=true`；HTTP Responses、WebSocket HTTP bridge 和 WebSocket v2 均由 `backend/internal/service/openai_gpt56_long_context_billing_test.go` 覆盖。Fast/Flex、分时倍率、长上下文档位、提链换算和媒体价格快照仍须在发布前用同一费用明细矩阵复核，禁止重复计费。
- 候选保留私有 `173-179`、`192-194` 和此前官方 `194-221`，新增官方 `222-230`。三份 `194`、两份 `225`、两份 `226` 必须按完整文件名和 checksum 独立共存；不得按数字前缀覆盖、重命名或合并，`_notx` 文件继续按非事务语义执行。
- 发布分类为 `image-update-required`。私有 annotated Tag `v0.1.183-52t.4` 包含 `[image-update-required]`；不可变镜像 `ghcr.io/hxly520/sub2api:0.1.183-52t.4` 的 manifest digest 为 `sha256:02ae7c6248110ddb862358701fb912202da9429ec5a535a8918c1a9bf7bf95bf`，含 `linux/amd64` 与 `linux/arm64`，发布源码与 OCI revision 均为 `b21d92c5239a2aabd47d867e3b3bbb311d2b4272`。amd64/arm64 manifest digest 分别为 `sha256:20c07f95c49068cf866fa2a5bfe4f2db53213c86ed6910eb30670f4e5143109e`、`sha256:d1c29177c7dda839ad9433932800b4d45367c5d183a1ea3e140f6b6ee6b3ac26`。后台在线热更新必须拒绝该版本；代表当前生产版本的 `main` 仍保持不变。
- `2026-08-28` 仅执行 `docker pull ghcr.io/hxly520/sub2api:0.1.183-52t.4` 将候选拉入服务器缓存。缓存 amd64 image ID 为 `sha256:3a7d99a2655717de1fdc4952c2d78ec25bdb02f543820ce9a6b6e47f353f7518`，RepoDigest 与发布 manifest digest 一致，OCI revision 为 `b21d92c5239a2aabd47d867e3b3bbb311d2b4272`，创建时间为 `2026-08-27T19:13:15.467257791Z`。拉取前后运行中 Sub2API 均为容器 `678a3b17cdb6...`、旧 image ID `sha256:70b83c7356782ea58ffb4e9343d4c2f380b27afe154e5424f70f8841b957b042`、启动时间 `2026-08-27T12:57:44.952658064Z`、restart count `0`、healthy；未执行 Compose、替换、重启、迁移或配置修改。生产仍为 `v0.1.176-52t.1`。
- `2026-08-28` 本地 handler/service 全包、媒体单次提交回归与 `golangci-lint v2.13.0` 均通过；GitHub run `33105459243` 的质量、安全、版本、前端与 Release 门禁全部通过。Release 附件 digest、`update-manifest.json` 的版本 `0.1.183-52t.4`、source commit、`image-update-required` 策略以及 GHCR 双架构 manifest 已逐项复核。服务器缓存已完成；数据库备份、维护者人工 Compose 切换和生产冒烟仍为 `pending`。
- 生图工作台已独立升级到 `ghcr.io/hxly520/infinite-canvas:v0.16.0-52t.1`，manifest digest `sha256:8a26b1732aaa672811dcf4264fa30226a4171b63ef3db433e370dd1e132b9bcf`，OCI revision `e1a9fac6407d0894c0b5dc60fc6e4d0fefc2eee7`。Compose 备份为 `/home/api/sub2api-deploy/images/docker-compose.before-v0.16.0-52t.1-20260827-130407.yml`；只重建 `app` 服务并完成 HTTP 探活，Sub2API 容器 ID、启动时间和 restart count 前后完全一致。

### 0.6 2026-08-08 额度卡费用只读审计与悬停修复（历史，仅审计）

- 当前候选代码提交为 `0948f0191c18045d8d04ccbf275ac4688d2c39af`，基线为 `v0.1.172`。本轮只修改仓库代码、测试和文档；没有替换或重启生产 Sub2API、积分、PostgreSQL、Redis 或生图工作台容器，也没有执行新的生产迁移。
- 对额度卡 `link-card-1786156809-1` 做了只读精确核对：对应 `api_keys.id=161`、创建者 `user_id=1`、发行倍率 `0.0800`，最新 `usage_logs.id=391794`。原始费用为输入 `0.0050050000`、输出 `0.0005100000`、缓存读取 `0.0017920000`，缓存写入及图像费用为 `0`，`total_cost=0.0073070000`、`actual_cost=0.0005845600`、原生倍率 `0.0800`。
- 精确关系为 `0.005005 + 0.000510 + 0.001792 = 0.007307`，`0.007307 * 0.08 = 0.00058456`，额度卡按 `actual_cost / 0.08` 显示 `0.007307` 正确。原生 Sub2API 使用记录将 `0.0005845600` 以 6 位小数显示为 `0.000585`，用这个已四舍五入值再乘 `12.5` 才会出现 `0.0000055` 的显示级误差；不存在漏算缓存或资金计费异常，不调整计费逻辑。
- 额度卡详情已复用原生 `UsageTable` 的 Token/缓存/图像费用、计费模式、类型、端点、延迟、请求 ID 和时间字段；刷新并发读取 `/me` 与使用记录并在成功、失败、会话过期后恢复按钮状态。费用和 Token 悬停面板改为 `body` Teleport，动态测量后在视口上下左右边界内钳制，窄屏换行并允许纵向滚动，首行不再被上方容器遮挡。
- 验证证据：后端 `go test -p 1 ./... -count=1` 通过；前端全量 Vitest、`vue-tsc --noEmit`、生产 `vite build` 通过；额度卡/原生 `UsageTable` 定向 Vitest `26/26` 通过；桌面和 `390x844` 移动端悬停面板均无横向溢出。候选镜像仍需由后续 GitHub Actions 构建并只上传服务器归档，生产容器继续由维护者手工切换。

### 0.7 2026-08-09 v0.1.172 候选镜像构建与服务器归档

- GitHub Actions Cachecompat Image run `31266208097` 已成功完成，代码提交为 `7fe54f0856ee8868d7893baa8ee6ea2213e15d96`；容器内 `-version` 冒烟通过，DockerHub 和 `latest` 均未发布。
- 不可变镜像为 `ghcr.io/hxly520/sub2api:0.1.172-7fe54f0856ee`，GHCR registry digest 为 `sha256:e775f82c4c748497c422313236c9ff566aa7f0bca807d73c9499fbce9025e321`。本地归档位于仓库外 `C:\Users\Mr.O\Documents\sub2api\_build\image-7fe54f0856ee\sub2api-0.1.172-7fe54f0856ee-linux-amd64.tar`，大小 `43,584,000` bytes，SHA256 为 `b522368d46d60eefee227700dafca66f7fd839ac1b1a402c9cc1982e0ddc6e7a`，`crane validate --tarball` 通过。
- 同一归档已上传至 `/home/api/sub2api-deploy/image-archives/sub2api-0.1.172-7fe54f0856ee-linux-amd64.tar`，远端 SHA256 完全一致，权限 `0600 root:root`；服务器已 `docker load`，候选 image ID 为 `sha256:88c34f7a4c4c175c2baa5699a5bb2f25ad7256cfd69396f541fb2430b98dc06a`，OCI revision 与版本标签正确，候选 `-version` 冒烟通过。
- 归档和加载前后运行容器均保持 `d028e112b509`、镜像 `ghcr.io/hxly520/sub2api:0.1.169-b3e230220a9d`、healthy、restart `0`、原启动时间不变；没有执行 Compose、迁移、流量切换或服务重启。候选由维护者手工决定切换窗口。

### 0.8 2026-08-09 v0.1.172 手工切换与提链全用户正式开放（历史，仅审计）

- 维护者已手工切换 Sub2API 到不可变镜像 `ghcr.io/hxly520/sub2api:0.1.172-7fe54f0856ee`，运行容器为 `6aef5ed35699...`，OCI revision 为 `7fe54f0856ee8868d7893baa8ee6ea2213e15d96`，启动时间 `2026-08-09 00:33:11 CST`；当前 `healthy`、restart count `0`。PostgreSQL、Redis、积分服务和生图工作台未重启或替换。
- `194_link_cards.sql` 已在生产数据库应用；本次只在 `settings` 表事务内更新提链门禁：`link_cards_enabled=true`、`link_cards_development_mode=false`。开发名单 `[1]` 与旧兼容键 `link_cards_rollout_user_id=1` 仅作为休眠回滚值保留，在正式模式下不参与授权判断，因此不再限制用户 ID 1，所有已认证且状态正常的注册用户均可访问提链中心。回滚 SQL 与变更前设置快照保存在服务器 root-only 目录 `/root/sub2api-rollbacks/link-cards-global-20260809-005913`。
- 全用户只读验收：非 ID 1 用户 `2` 的 `/auth/me`、`/link-cards/access`、`/settings`、`/groups`、`/cards?page=1&page_size=10`、`/usage?page=1&page_size=10` 均为 `200`，access 为 `enabled=true、allowed=true、development_mode=false`；用户 1 access 及管理员 settings/groups/cards/usage 均为 `200`。未认证提链 access 仍为 `401`。
- 真实网关验收：活动提链 Key `api_keys.id=161` 请求 `/v1/models` 返回 `200`（3 个模型）。验收前后该卡仍为 `active`，发行金额 `10.00000000`、退款 `0`、在途预留 `0`；全站提链资金负数计数为 `0`，在途预留合计为 `0`。API `/health=200`，额度卡 `/card=200`，`/login` 继续 `302` 到 `/card`。
- 重要边界：开启用户中心门禁不会停止已激活提链 Key 的网关请求；网关仍按 Key 状态、原生用户/分组权限、并发、RPM、额度和原生计费链路控制。若需紧急停止已发行 Key，必须在管理员控制台冻结 Key 或撤销授权分组后再对账，不能只依赖入口开关。

### 0.9 2026-08-11 私有 Release 切换与公开静态页面同步

- 维护者已手工切换 Sub2API 到 `ghcr.io/hxly520/sub2api:0.1.172-52t.1`。多架构 GHCR digest 为 `sha256:9fbcc6f14374b0a010f3bbe70ba5f0c94ecc634616de3cc48bafca50dc2d87a6`，运行 image ID 为 `sha256:be179a20cb42064686580d4bb1d0e5f87f6c5933c78f3d08d3b23cc3c7bae0c2`，OCI revision 为 `17cc682d26795abc8f5ea16f4d3cf33366c0a676`。容器 `d531995c1f35...` 当前 healthy、restart `0`。
- 根首页并不由镜像直接提供。Nginx exact-root 仍读取 `/home/api/sub2api-deploy/public/index.html`，因此已把同 Release 的 `public-landing-index.html` 原子部署到该路径；线上 SHA256 为 `e09a1c17aa999373f44b7e16d6ed0d74e238acaae846aece625feeb25820b368`，旧文件备份为 `/home/api/sub2api-deploy/backups/homepage/index.html.20260811-112651.bak`。
- 帮助中心源码提交 `fe952f1bc` 将页面统一为公开首页的冷白/电蓝风格，并新增新手、积分、提链、额度卡使用、分销和自动发货模板。宿主 `/home/api/sub2api-deploy/help/index.html` 已原子替换，SHA256 为 `8aa5dd4edb9b61c0f137d06b1105e2633ee80491ddf34e70b3dab3da174ec8b7`，旧文件备份为 `/home/api/sub2api-deploy/backups/help/index.html.20260811-120439.bak`。
- `api.52token.org` 与 `52token.org` 的根首页和 `/help/` 均通过本机 TLS 源站与 Cloudflare 公网双重 SHA256 核对；帮助页标题为“52Token 帮助中心”，5 个新增角色锚点齐全。Playwright 在 `1440x900` 和 `390x844` 下均为 `clientWidth=scrollWidth`，上传 Logo、积分、提链和分销章节正常渲染。
- 两次静态页面替换都先执行 `nginx -t` 并保留原文件，未 reload Nginx、未重启或替换 Sub2API/积分/PostgreSQL/Redis/工作台容器，也未修改数据库。后续 Release 必须同时携带 `public-landing-index.html`、`public-help-index.html` 和各自 SHA256；切换镜像不能代替这两个宿主文件的原子发布。

## 1. 权威来源

- 私有仓库：`hxly520/sub2api`。
- **历史 v0.2.5 发布记录**：当时发布官方 `v0.2.5` 与私有 `v0.2.5-52t.1` 候选；生产仍运行 `v0.2.1-52t.3`。该版本记录中提到的媒体冻结保留范围已于 2026-12-08 退役，不是当前升级要求。额度卡/提链只留不可变迁移与历史审计。
- 当前生产 Sub2API、积分服务及其容器身份以第 0 节为准。自动化不得替换 Sub2API；积分服务允许在备份、不可变镜像、仅单服务 Compose 和完整验收边界内独立发布。
- `2026-08-01 22:34 CST` 仅更新积分服务镜像和运行门禁：本地归档 SHA256 为 `bbf7d051b2295f230e65d80b77d5ecaf7dac0a049a576fa78e04eb586583ce1f`，服务器 `docker load` 后运行 `bee059a1cec5`，启动健康、restart `0`、无启动错误；Sub2API 容器未更换版本。`POINTS_SYSTEM_ENABLED=true`、`POINTS_USER_ACCESS_MODE=all`，两份 preview list 为空；当前签名 user-access 对用户 1、2、11、174、187 均返回 `200/allowed=true`。
- 生图工作台唯一源码：[`hxly520/infinite-canvas`](https://github.com/hxly520/infinite-canvas) 的 `main`；它独立于Sub2API版本发布。
- 独立积分系统源码：本仓库 `points-system/`。它复用现有 PostgreSQL 实例和 `sub2api` 数据库中的独立 `points` schema，不再部署第二个 PostgreSQL；实际容器、schema、域名和 Nginx 状态以本文件后续发布记录为准。
- 提链/额度卡历史契约仅作审计：它当时是 Sub2API 内置功能；第 0.8 节只证明 2026-08-09 当时曾开放，不代表当前候选能力或 2026-10-24 生产状态。
- 生产主机：`107.172.147.76`，SSH登录用户为 `root`；认证信息由仓库外的密码管理系统保存。
- 生产部署根：`/home/api/sub2api-deploy`。
- 生产变更原则：镜像必须在 CI 或受控本机构建环境完成并验证，服务器只负责拉取或 `docker load`；不在生产机编译源码、前端、二进制或镜像。

正式维护不得使用 shallow、partial clone 或 sparse checkout。升级前必须确认完整历史、完整对象和官方 tag均已获取。

## 2. 2026-07-26 历史只读生产快照

盘点时间：`2026-07-26 20:41 CST`。本节只用于还原升级前历史状态，不代表当前生产；盘点期间未安装软件、写文件、重启、reload或修改配置。

| 项目 | 已确认状态 |
| --- | --- |
| 操作系统 | Ubuntu 24.04 LTS，Linux `6.8.0-136-generic` |
| 主机资源 | 2 vCPU，1.9 GiB内存，1 GiB Swap；根盘34 GiB，剩余约26 GiB |
| Docker | Docker `26.1.4`，Compose `v2.27.1` |
| Sub2API | `gptcodex/sub2api:0.1.164-08fbef836b9c`，OCI revision完整匹配 `08fbef836`，healthy，restart/OOM均为0 |
| PostgreSQL | `postgres:17.8-alpine`，healthy，数据库约935 MB |
| Redis | `redis:8-alpine`，服务版本8.8.0，healthy，约3,079个键、266个连接、2.92 MB数据 |
| 画布工作台 | `ghcr.io/hxly520/infinite-canvas:sha-24f7826`，revision `24f7826cc9b93a64b1a0d9d80a9de825e32f52cd`，首页HTTP 200 |
| 积分与签到 | 该历史时点没有对应容器、端口、数据库或 Nginx 入口；当前状态见 2.2 节 |
| Nginx | `1.20.1`，手工维护二进制，`nginx -T`验证成功，systemd restart为0 |
| 本地端口 | Sub2API `127.0.0.1:8080`；画布工作台 `127.0.0.1:15731` |
| 对外端口 | `22/80`监听IPv4和IPv6；`443`仅IPv4 |
| 镜像回滚 | 当前daemon没有上一版Sub2API镜像；所有镜像均无 `RepoDigests`，尚无可验证的本机不可变回滚点 |

该历史时点的镜像版本、OCI revision 和仓库私有 v164 应用代码完全一致。`08fbef836` 仍是升级差异审计与二开回归的历史基线，但当前生产版本必须以 2.2 节的镜像、revision 和容器运行态为准，不能只凭前端版本文字判断。

### 2.1 2026-07-29 媒体异常冻结核销

- 核销前发现24条历史异常冻结，共 `2.42 U`。逐条关联媒体任务和成功结果后，22条无出图证据的冻结退款 `2.32 U`；2条存在成功出图证据的冻结按原报价结算 `0.10 U`，对应 hold ID `298`、`323`。
- 核销在单一数据库事务中执行，完成后旧异常冻结为0；相关余额缓存随后失效。生产 Sub2API 镜像、容器、Nginx和画布工作台均未变更。
- 审计记录为 `audit_logs.id=3339`，request ID `hold-reconcile-20260729`。操作前回滚快照位于 `/home/api/sub2api-deploy/backups/media-hold-reconcile-before-20260729-195009.jsonl`，SHA256 为 `57770ff7ca39ba929a66efd8dce7c180babf887768dc0d39852055dd3b327fdd`。
- 私有提交 `9f1b6bae` 曾增加明确失败即时退款、未知终态保留冻结、成功费用按报价封顶及全站到期冻结后台核销；该功能曾包含在 `v0.1.169-1a4a690dd999` 历史生产基线中。2026-12-08 决策已将私有媒体冻结/核销退役；本条保留为历史实现及当时资金事件审计，不构成当前 worker 或核销要求。

### 2.2 2026-07-30 历史运行基线

- Sub2API：`ghcr.io/hxly520/sub2api:0.1.168-339422728b2c`，OCI revision `339422728b2ceb87b4a81bb08229d370c4ca589d`，image ID `sha256:a8abdd92bb9f59082d9bbecbdf4812b8f1a441aed4f189bc674104f07074625b`；容器 healthy，restart count `0`。
- 积分服务：`ghcr.io/hxly520/sub2api-points:0.1.168-c0fe91506bca`，OCI revision `c0fe91506bca60dfcc96b6d868b48b30d2ca86f0`，image ID `sha256:a6a899da83a5e82eccb9bd8c2473b72c274d32d6c78e8d50774654f21dfd166b`；容器 healthy，restart count `0`。registry digest 为 `sha256:8a9b7f51ce454450fc797aeeb7bfea008351cdba354327ae6cf40d3ddbdb4148`；服务器通过 SHA256 为 `d8bed76bd257e4ecb3e72dddb5e26c11147274738a3e7e316e2015c85568ef7d` 的本机构建归档执行 `docker load`，没有在生产机编译或构建。
- 两个服务复用 PostgreSQL `17.8` 的同一个 `sub2api` 数据库。积分写表位于独立 `points` schema，共 19 张表、2 条积分迁移；`points_app` 写角色连接上限为 8，`points_usage_reader` 只读角色连接上限为 4 且只允许读取 `usage_logs` 指定列。
- Sub2API `public.schema_migrations` 当前共 250 条记录，私有迁移 `192_media_balance_hold_reconciliation_index_notx.sql` 和 `193_points_balance_credit_ledger.sql` 均已应用；积分迁移只记录在 `points.points_schema_migrations`，两套迁移表不得混用。
- 首次积分部署前备份位于 `/home/api/sub2api-deploy/backups/sub2api-before-points-20260730-033634.dump`，SHA256 为 `b48e6a8d8bcb2d50f12e301da16ece87174f94edf535702aa12e575cbed3c293`。积分服务的启动、建 schema 和 Nginx 平滑 reload 均未停止 Sub2API 业务。
- Sub2API 加固镜像已由维护者切换上线；积分中文双工作区镜像也已独立切换，过程中 Sub2API 容器 ID、启动时间和镜像引用完全未变。积分切换前备份位于 `/home/api/sub2api-deploy/backups/points-ui-c0fe91506bca-20260730-190702/`，其中 `points-schema.dump` SHA256 为 `b9b0e477267b6710a8a3df8cb311f5f5707c9f1779cf265a47623e2ce98b53dd`。
- exact-root 公开首页由 Nginx 读取宿主 `/home/api/sub2api-deploy/public/index.html`，不属于 Sub2API 镜像层。`2026-07-30 16:19 CST` 已原子更新为仓库新版，宿主与 Nginx 响应 SHA256 均为 `86eb43d94050780fd9dc81da6e189c469f709bffa11c63eed195cdc065d229e5`；旧文件备份为同目录 `index.html.bak-20260730081909`，未重启 Nginx 或 Sub2API。

### 2.3 2026-07-31 至 2026-08-01 运行演进

- `2026-07-31 22:05 CST` 只读核对：Sub2API 容器为 `c37a7a014997...`，运行 `0.1.169-04a19ca082ee` / `04a19ca082ee43853573795d1385727bd38f20e9`，image ID `sha256:b2fcce5b...`，healthy、restart count `0`；Compose 已引用同一不可变标签。
- 同次核对的积分容器为 `e92b5ddc872b...`，运行 `0.1.169-04a19ca082ee` / 同一 OCI revision，image ID `sha256:568c1af8...`，healthy、restart count `0`；Compose 已引用同一不可变标签。`points` schema 的 21 张表和 3 条迁移为此前已核验基线，普通更新不得重跑历史作业。
- `2026-07-31 22:05 CST` 同次核对时，policy v3 已启用，比例 `10.00:1`，刷新 `00:05`，签到关闭。全历史作业 `5174eef7-5f0a-4a17-b4f1-f50840940f64` 已成功；当时共有 29 个积分账户、316 条每日快照、311 条积分账本，`needs_review=0`，签到与余额发放记录均为 0。用户 ID 1 当时的核对值为总积分 `7514.94`、昨日积分 `938.07`。
- 上述历史作业是当前 schema 的一次性基线，后续积分镜像更新不得重新执行 `activate`、`plan`、`apply` 或 `resume`。日常积分只由 `00:05` 调度和滚动差量对账维护。
- 分阶段开放保持 `points_system.enabled=false`，并仅设置 `points_system.preview_user_ids: [1]`。`2026-07-31 22:06 CST` 已在不重启容器的前提下把 `POINTS_SYSTEM_PREVIEW_USER_IDS=1` 原子写入 root-only `bridge-secrets.env`，备份位于 `/home/api/sub2api-deploy/backups/points-preview-user1-20260731T220613+0800`，`docker compose config -q` 通过；该值当时要等维护者手工切换包含预览能力的新候选后加载。`2026-08-01 01:04 CST` 的后续核对已确认切换完成，用户 ID 1 可看到菜单、访问 `/points` 并获取 user ticket，其他用户即使手工访问 URL 也由服务端拒绝；签到仍由 policy 独立保持关闭。
- `2026-07-31 23:27 CST` 积分服务已独立切换为 `f79803bb73d6`，root-only `points.env` 固定 `POINTS_USER_ACCESS_MODE=preview`、`POINTS_USER_PREVIEW_IDS=1`。真实签名票据验证用户 2 在积分端为 `403`，用户 1 嵌入工作区、历史用户名字段、每日积分、管理员工作区和注销均正常，全部测试 session 已清零。该记录只证明旧镜像运行态；下一候选必须改验 `login_email`，切换前先把 `points_app` 扩展为 `id/email/username/deleted_at` 双读兼容态，验收后再收敛到 `id/email/deleted_at`。Sub2API 当时仍为原容器和 `04a19ca082ee`。
- `2026-08-01 01:04 CST` 再次只读核对确认，维护者已把 Sub2API 手工切换为 `f79803bb73d6`：容器 `63d320fbf6ca...`，启动时间 `2026-07-31T15:47:53.260825915Z`，healthy、restart count `0`。积分服务仍为容器 `05f43434fc20...`、同 revision、healthy、restart count `0`；该核对没有修改配置、数据库、容器或镜像。此后所有“Sub2API 仍为 04a19ca”文字只表示对应时间点的历史事实，不再表示现状。
- `2026-08-01 04:59 CST` 积分服务独立切换为 `e39c78bf8f6c`：切换前全库 backup SHA256 为 `099a567598f64b07b25678e9fccb43f941f3daf41191beaddf73369f1fbc4574`，ACL 阶段 A 事务为 `1960217`，Compose 回滚点为 `backups/compose.pre-e39c78bf8f6c-20260801-045914.yml`。新容器 `11b1f9820fa7...` healthy、restart count `0`；启动对账 `changed_users=0`，29 账户、328 快照、322 账本和 187 个 Sub2API 用户均未变化。Sub2API 仍为原容器 `63d320fbf6ca...` 与 `f79803bb73d6`，没有重建或重启。
- `2026-08-01 08:17 CST` Taste 数字工作区积分镜像独立切换为 `e8d73f3e6655`：切换前全库 backup 位于 `/home/api/backups/points-release-e8d73f3e6655-20260801-081507/sub2api-full.dump`，SHA256 为 `843ff7734791e92517c9bb02b56eb7b033c1e0662b50936d0cf44ea4d4c76df7`，`pg_restore -l` 共 1,291 行；同目录保留 Compose、切换前后计数、容器身份和启动日志。新积分容器 `1166d2ff140c...` healthy、restart count `0`，启动对账 run `0144d6a3-3158-4e73-ad94-e03de54dcb9a` 读取 30,078 行和 12 个来源用户，`changed_users=0`。29 账户、328 快照/修订、322 账本、187 个 Sub2API 用户以及空签到/发放表均未变化；Sub2API 仍为原容器 `63d320fbf6ca...`，没有重建或重启。
- `2026-08-01 00:05 CST` 积分自动调度成功结算 `2026-07-31`，来源用户 12、来源行 30,078、变更用户 12；只读复核后共有 29 账户、328 快照、328 修订、322 账本，`needs_review=0`，签到/签到尝试/余额发放/发放尝试均为 0。该正常调度没有新增或重跑历史基线作业。
- 4 个遗留 `points_shared_*` 测试 schema 已清理。清理前备份位于 `/home/api/sub2api-deploy/backups/points-test-schema-cleanup-20260731-090001`，dump SHA256 为 `ecfc41fb6d3fbd332b3b0b86f9f8707257a81d4c266d9c6a7d6290c9ce661c29`，catalog 659 行；清理后测试 schema 为 0，正式 `points` 计数未变化。

### 2.4 2026-07-31 同步生图冻结核销与参数验证

- 发现 10 条超过 30 分钟、无成功 usage/任务证据的同步图片 `dispatched` 冻结，共 `1.02 U`；用户 1 为 `0.20 U`，用户 160 为 `0.82 U`。root-only 操作前备份位于 `/home/api/sub2api-deploy/backups/media-hold-no-output-refund-20260731-092046`，custom dump SHA256 为 `77c60a5611000d4c3ae945f0ce71f85e99005393e1416a843a1ae5c98a9706b7`。
- 固定 ID、总额、用户数和成功证据断言均通过后，在单一事务中把 10 条全部退款并标为 `released`；审计为 `audit_logs.id=3814`、request ID `hold-refund-no-output-20260731`。完成后 active hold、active 金额和非零冻结用户均为 0，Sub2API 未重启或替换。
- 使用工作台精确自动质量参数的主分组请求在 99 秒后成功生成 1 图，hold `408` 已 `captured` `0.10 U`，usage `219522` 只记一次；生成后 active hold 和非零冻结用户仍为 0。参考图 SHA256 为 `bc8a8bcabcbdc33429d035e9be90d61bef539fbc03811b8bc53f575a93f5b6c6`。
- 历史 `v0.1.169-1a4a690dd999` 曾把同步 `/v1/images/generations` 未知终态冻结窗口从通用 24 小时缩短为 30 分钟，并按当时实现处理失败退款及异步任务窗口。该私有分流规则已退役；当前候选遵循官方媒体行为，不运行旧冻结窗口或清算 worker。

## 3. 域名和进程边界

活跃域名包括：

- `52token.org`
- `api.52token.org`
- `image.52token.org`
- `video.52token.org`
- `points.52token.org`

活动业务域名的目标清单只允许上述 `52token.org` 系列。`gpt-codex.top` 及其子域名已经淘汰，不应作为生产入口、回滚入口或仓库外依赖。`2026-08-01 08:29 CST` 只读执行 `nginx -T` 时仍发现 `/etc/nginx/conf.d/sub2api.conf`、`sub2api-api.conf`、`sub2api-images.conf` 加载了旧域名 server block；维护者后续已报告人工处理，但仓库尚未记录处理后的 `nginx -T`、证书引用和线上响应复核，因此当前状态记为“已处理、待只读验收”。下一次服务器盘点必须确认旧 server block 与证书引用均不存在、`nginx -t` 通过且旧域名不再响应；在此之前不得把旧域名写入新的积分 Origin、前端配置或发布说明。

主要链路：

```text
Cloudflare -> Nginx :443 -> 127.0.0.1:8080  Sub2API
                         -> 127.0.0.1:15731  独立画布工作台
                         -> 127.0.0.1:8090   独立积分服务
（旧版私有媒体链路）Cloudflare Worker -> 加密媒体URL -> 上游媒体源
```

- `api.52token.org` 是Sub2API完整API入口。
- 生产既有 Nginx `image.52token.org` 路径映射曾将获准的图片、Gemini、视频和任务路径转到 Sub2API，其余页面转到独立画布工作台；该映射是部署配置事实，不代表当前候选仍实现其旧私有路由。当前工作台图片走官方同步接口。
- `video.52token.org` 源站对媒体路径固定返回404、由 Cloudflare Worker 截获，是既有生产 Nginx/Worker 配置快照；候选不生成私有签名媒体 URL，工作台同步图片不经过该域名。本轮不修改或清理这些配置。
- `points.52token.org` 只开放一次性 ticket、积分页面资源和积分 API；根路径与公网健康路径返回404，无积分会话时页面和静态资源返回401。普通用户菜单、`/points` 和 user ticket 由 Sub2API 服务端按用户授权：`points_system.enabled=true` 时对全部有效用户开放；全局关闭时只允许 `points_system.preview_user_ids` 中的用户。积分服务还按当前生效 policy 对用户 ticket、页面、资源和 API 二次拦截；预览白名单不能绕过桥接完整性、policy、角色、ticket 或 session 校验。
- `15731` 工作台源码不属于本仓库，唯一源码来源是 [`hxly520/infinite-canvas`](https://github.com/hxly520/infinite-canvas)。生产实际运行的是该仓库构建镜像内的 `/usr/share/nginx/html`。
- `basketikun/infinite-canvas` 仅是工作台的上游参考与合并来源，不是52Token生产构建源；Sub2API仓库也不得复制一份工作台源码形成第三个来源。
- 宿主 `/home/api/sub2api-deploy/images` 只是未挂载、无 `.git` 的旧 `v0.5.0` 页面快照，已退出构建、发布、运行和回滚链路；Nginx不得以该目录作为页面fallback。
- 2026-07-26盘点时工作台镜像固定在 `sha-24f7826` / `24f7826cc9b93a64b1a0d9d80a9de825e32f52cd`。当日仓库 `main` 为 `3949dc8bd65aee4c6e2f0e92414b5dc830ea23f5`，仅比生产revision多一个文档提交；生产仍以镜像OCI revision和digest为准，不能以滚动 `main` 或 `latest` 推断。
- 工作台仓库当前 `VERSION=v0.5.0`、`web/package.json=0.1.0`、README徽章为 `v0.2.0`，且没有Git tag。这些页面/文件版本文字不一致，不能作为生产版本证据。
- 工作台默认API Base为 `https://image.52token.org`，默认只启用Image2和Gemini图片模型。文本、视频和音频模型默认空；相关能力需要明确配置其他API Base。
- 仓库内 `/batch-image` 是Sub2API自带批量生图页，与15731画布工作台不是同一产品。
- 积分服务已使用 `127.0.0.1:8090`，复用现有 `sub2api` 数据库的独立 `points` schema 和最小权限角色，由 Nginx 精确反代；没有新建 PostgreSQL 容器。Sub2API 菜单必须先生成一次性签名启动票据。积分域名根路径不能作为公开首页，未持有积分会话时 `/app/` 和 `/admin/` 均拒绝访问。
- 系统设置内的“积分系统”标签和管理员路由 `/admin/settings/points` 不受 `points_system.enabled` 或预览白名单影响，必须始终对已认证管理员可见，用于查看桥接状态并经 step-up 启动积分策略台。管理员状态接口只能返回 enabled/configured/active、URL、Key ID、TTL 等非敏感元数据，严禁回传 launch/credit 密钥原值。
- 用户入口仍在 Sub2API `/points` 的右侧内容区嵌入受票据保护的积分 iframe，左侧导航、Header、主题状态和上传 Logo 始终由 Sub2API 提供。已上线的积分 `e8d73f3e6655` 使用来源严格校验的实时主题同步，子页跟随 Sub2API 明暗切换但不能反向改写官方导航；父主题跨资料刷新持续生效，并用 Sub2API 的浅色中性层级、深色 `dark-950/dark-800/dark-700` 层级和 teal 主色覆盖表格、悬停、分页、状态标签及 Canvas。Taste 基线为 `VARIANCE 6 / MOTION 4 / DENSITY 5`，主积分焦点、低对比精密网格、真实同步状态、8 px 面板尺度和 reduced-motion 只作用于积分内容区；四张概览卡保持紧凑等高，两张记录表默认各 10 条并独立翻页。管理员在 `/admin/settings/points` 点击“打开积分配置”后，以新浏览器标签页打开受一次性管理员票据保护的独立策略台；原 Sub2API 设置页保持原位，页面底部不得再追加管理员 iframe。新标签页必须隔离 opener/referrer，并对浏览器拦截新窗口给出明确失败状态。
- Nginx 仅对含一次性 ticket 的 `/launch` 关闭 access log，防止查询串落盘；`/app/`、`/admin/`、静态资源、API 以及所有拒绝、越权和限流请求都必须保留访问日志。`api.52token.org` 对 `/api/internal/points/credits` 的公网 `POST/OPTIONS` 精确返回 `404`，积分容器只通过 Docker 网络直连该接口。

## 4. 当前官方图片模式与退役私有模式审计

| 模式 | 路由/触发方式 | 状态与结果存储 | 升级前检查 |
| --- | --- | --- | --- |
| 官方同步图片 | `/v1/images/generations`、`/v1/images/edits` | 当前 HTTP 请求 | 工作台使用此模式；不依赖对象存储。检查官方响应、错误和浏览器交付，不触发重复生成 |
| 官方后缀异步图片 | `/v1/images/*/async`、`/v1/images/tasks/{id}` | Redis `image_task:*`，结果按官方配置转存对象存储 | 默认未启用；仅有调用方实际使用时核验开关和完整对象存储配置及官方重启限制。工作台不调用此模式 |
| 官方内置批量图片 | `/v1/images/batches*`、前端 `/batch-image` | PostgreSQL `batch_image_*`；Redis队列/锁/重试及官方供应商存储 | 按官方配置核验队列/worker和任务；保留官方账务，包括其使用的 `users.frozen_balance`，不得清零 |
| 旧私有 provider 异步图片（已退役） | 历史请求体 `async:true` | 历史 `media_generation_tasks`、`media_balance_holds` | 只读审计历史任务/hold；不启动旧 worker、不续跑、不自动核销、退款或清理 |

图片本体和用户浏览器IndexedDB内容不在生产数据库盘点范围。当前图片同步、官方后缀异步和官方批量是不同的官方能力，工作台固定采用同步接口；旧私有 provider 异步为退役历史。`infinite-canvas` 的画布、素材、生成记录和API Key主要保存在浏览器本地；容器没有数据卷不代表工作台升级没有本地数据兼容风险。

## 5. 数据与迁移基线

- 当前 Sub2API `public.schema_migrations` 共记录 250 条迁移；`2026-07-26` 的 243 条仅是升级前历史快照。
- 历史私有提交 `08fbef836` 的 239 个 SQL 文件与当时数据库 checksum 全部一致，无缺失、无不匹配；数据库另保留4个历史迁移记录：`020_widen_accounts_type.sql`、`021_add_accounts_strip_reasoning_effort.sql`、`159_openai_first_response_settings.sql`、`160_media_generation_tasks.sql`。
- 私有迁移 `173_media_generation_tasks.sql` 至 `179_media_balance_hold_dispatch_state.sql` 已进入生产，禁止改名、删除或修改内容。
- 私有迁移 `192_media_balance_hold_reconciliation_index_notx.sql` 已进入生产并提供全站到期冻结扫描索引；继续按 `_notx` 语义执行，禁止修改 checksum。
- 私有迁移 `193_points_balance_credit_ledger.sql` 已进入生产，为积分服务向 Sub2API 幂等发放余额。积分服务自己的 4 条迁移位于同一数据库的独立 `points` schema，共 21 张表，并记录在 `points_schema_migrations`；不得写入或混入 Sub2API `public.schema_migrations`。第三条迁移保存一次性历史作业及逐日游标，当前生产作业已成功且不得重跑；第四条迁移增加原始消费阶梯与可空金额上限，不增加新表。
- 私有迁移 `194_link_cards.sql` 已于 `2026-08-08` 进入生产，扩展 `api_keys` 并创建提链分组授权、永久幂等和不可修改资金流水表；生产 checksum 为 `7a40799ddd3379acda1a3f704f110d81278a8d38705cd965325880996a8d23b4`。它已纳入不可变审计清单，禁止改名、改号、删除或修改 checksum；当前候选 migration runner 按完整文件名跳过它，不执行该产品迁移，不清理历史表/行。
- PostgreSQL实际 `max_connections=100`；当前应用连接池配置为 `max_open=256`、`max_idle=128`，存在连接上限不匹配。
- 升级前必须备份数据库并记录备份校验、恢复命令和保存位置。积分首次部署备份及 SHA256 已记录在 2.2 节；这不替代后续版本升级的独立新备份，也不代表已建立定时备份或完成隔离恢复演练。

## 6. 已识别但未整改的风险

下表来自 `2026-07-26` 历史只读盘点。本节保留当时风险证据，不代表所有状态至今未变；执行整改或升级前必须重新只读核验。

| 风险 | 当前事实 | 影响 |
| --- | --- | --- |
| Redis持久化参数未生效 | Compose的 `sh -c` 命令被换行拆断，实际子进程只有 `redis-server`；AOF关闭，只使用默认RDB | 容器/主机故障时可能丢失最近缓存、队列和异步任务状态 |
| Redis主机参数 | `vm.overcommit_memory=0`，Redis持续提示后台保存风险 | fork或后台保存可能失败 |
| Redis认证 | 未启用认证，只依赖Docker内网；healthcheck产生空密码AUTH警告 | 网络边界变化时风险扩大，日志有持续噪声 |
| 数据库连接池 | 应用256个最大连接，PostgreSQL只允许100 | 高并发时可能耗尽数据库连接 |
| 环境变量未落地 | `.env` 有106项，Compose只引用47项；63项不会进入容器 | 日志、H2C、调度、Dashboard和PG调优等设置可能与文件表象不一致 |
| Docker日志 | `json-file`无轮转；Sub2API stdout约115 MB且仅约4.6小时 | 长期运行会持续占用磁盘 |
| 镜像回滚 | 无RepoDigest，daemon无旧Sub2API镜像 | 无法仅靠当前主机快速、可验证回滚 |
| 资源限制 | 全部容器无CPU、内存、PID限制，也未收缩capability | 单服务异常可能影响整机 |
| 源站防护 | UFW关闭、iptables `INPUT ACCEPT`；源站锁依赖Nginx，80默认server未套Cloudflare判断 | 配置遗漏可能绕过Cloudflare边界 |
| TLS私钥权限 | 2026-07-26 历史盘点发现 5 个证书私钥为 `0644`；其中包含已淘汰域名的历史文件，不代表活动域名状态 | 非特权本地用户可读历史私钥；活动 `52token.org` 系列证书仍须独立核对并收紧权限 |
| SSH | 允许root密码登录 | 凭据泄露影响面大 |
| URL安全 | URL allowlist/SSRF校验关闭，并允许HTTP与私网host | 管理配置错误时可能访问不应访问的地址 |
| 备份 | 未发现应用、PostgreSQL或部署目录定时备份；现有backups主要是Nginx/配置快照 | 数据恢复点不明确 |
| 工作台运行保障 | 无Docker healthcheck、资源限制和日志轮转 | 页面HTTP 200之外缺少持续健康信号 |

整改必须另开变更任务，先备份、演练和验证回滚；不得在只读盘点任务中顺手修改生产。

## 7. 日志与健康解释

- `/health` 只证明HTTP进程响应，不证明PostgreSQL、Redis、队列和媒体计费健康。
- `2026-07-26` 盘点时 Sub2API 近6小时约38,545行日志，其中671条WARN、86条ERROR；主要为上游403/502/503、内容风险拒绝、客户端取消和正确执行的自动重放抑制。这些计数是历史窗口，不可用于判断当前版本错误率。
- 同一历史窗口内 Nginx 最近5,000次请求中4,840次为200、46次为502。启动初期有应用尚未就绪导致的源站拒绝，之后未发现本地服务崩溃。
- 同一历史窗口内工作台近6小时日志无warning/error。
- 当前积分 Nginx 只对 `/launch` 关闭 access log；其他路径必须保留日志。内部 credit 公网拒绝、应用 fail-close 限流和积分容器日志应按同一时间窗关联，但不得记录 HMAC、ticket、cookie 或密钥原值。
- 排障时应按同一时间窗关联Nginx 499/502/504/524、Sub2API request ID、账号/代理脱敏标识和上游终态；不得把原始prompt、认证头或媒体URL写入工单。
- `2026-07-30` 只读检查了当前容器 stdout、最近 7 天持久化轮转日志及 29,610 条 `ops_error_logs`，均未捕获 `Selected model is at capacity. Please try a different model.`，因此生产证据不能确认该错误对应的 HTTP 状态码、上游错误码或固定响应结构。兼容逻辑不得猜测状态码，只按精确消息识别 HTTP JSON、HTTP 200 `response.failed` 和 SSE `error`；先换其他账号，无其他候选时允许在同一账号使用剩余预算，总计最多两次重放，并且不得给账号降权、冷却或 runtime block。结构化重试日志应核对 `failure_reason=openai_model_at_capacity`、`retry_attempt`、`retry_max`、`backoff_ms`、账号和路由，不得记录请求正文。
- `2026-07-31` 对用户 1 的中断窗口做了只读关联：当日 26 条 Nginx `502` 均能关联真实上游 `502/503`；5 条 `499` 表示客户端先关闭连接，其中 4 条同时出现上游 `524`，另 1 条上游首响应等待约 `125.766s` 后由客户端取消。Nginx API 代理超时为 `1800s`，相关请求仅数秒至约 125 秒，Nginx error log 没有对应 proxy timeout，故不能归因 Nginx 主动截断。10:47 附近另有客户端断开后上游仍完成并落账的样本，此类优先检查 Codex Desktop、本地网络或任务取消。
- Responses 流一旦已经发送响应头，后续失败的 HTTP 状态仍会保留 `200`；客户端已断开时也没有通道再收到错误事件。因此排障不能把 `200` 或“没有错误码”直接当成上游成功。应检查是否收到 `response.completed/done/failed/incomplete/cancelled` 正式终态、是否只有 `[DONE]`、usage/output token 是否异常为零，以及 `openai.responses_client_disconnected` 的 `request_id`、`client_request_id`、`user_id`、`api_key_id`、`group_id`、`account_id`、`model`、`upstream_request_id` 和 `stage`。旧版本对“仅 `[DONE]`”会错误成功并静默 EOF；候选版本已改为缺终态时安全换号或向仍连接的客户端补 `response.failed`。

## 8. 只读盘点清单

每次升级前至少记录：

1. 主机时间、uptime、CPU、内存、磁盘和监听端口。
2. Docker/Compose版本、容器镜像tag、image ID、RepoDigest、OCI revision、创建时间、health、restart和OOM。
3. Compose路径、项目名、端口、挂载、网络及环境变量名称；敏感值只记录“已配置/未配置”。
4. `nginx -t`、生效server/upstream、Cloudflare来源判断、证书SAN和到期时间；不复制私钥。
5. PostgreSQL readiness、数据库大小、迁移总数、checksum差异和任务状态聚合；不读取prompt、URL或凭据字段。
6. Redis PING、持久化模式、内存、eviction、keyspace和队列长度；不转储任务内容。
7. 按实际启用的官方图片能力核验同步接口、官方异步开关/对象存储和官方批量队列；旧私有 `media_generation_tasks`/`media_balance_holds` 只做只读聚合审计，不运行私有核销 worker、不自动退款或清理，也不以 `users.frozen_balance` 总额推断私有 hold。
8. 15731工作台的 `infinite-canvas` 镜像tag、digest、OCI revision、首页状态、API Base、模型开关和近时段错误；确认旧 `images` 目录未挂载且未被Nginx引用。
9. 当前镜像与上一稳定镜像的tag、digest和数据库兼容边界。
10. 仅审计历史提链 Key/在途/流水聚合，不读取或保存完整 Key；核验候选认证、缓存和结算对旧 Key 失败关闭、不会扣创建者普通余额。原 194 文件/checksum/历史记录保留且 runner 精确跳过；不得通过旧配置恢复产品。

原始盘点输出只能保存到仓库外受控位置；Git文档只保留本文件这类脱敏结论。

## 9. 版本升级与镜像发布

本节保留生产事实和人工切换边界；私有 GitHub Release、`update-manifest.json`、后台二进制热更新、优雅重启/自动恢复及 Compose 双路径的标准流程见 [`PRIVATE_RELEASE_RUNBOOK_CN.md`](PRIVATE_RELEASE_RUNBOOK_CN.md)。在线更新不等于镜像更新：它不会改变镜像 digest、OCI 创建时间、Compose/Nginx、宿主 exact-root 页面、积分服务或工作台，分类为 `image-update-required` 时后台必须拒绝安装。

1. 从完整克隆的当前私有 `main` 创建 `codex/upgrade-vX.Y.Z-*`。
2. 获取并审阅目标官方Release tag；禁止直接跟随滚动官方 `main` 或部署官方 `latest`。
3. 解决协议、调度、官方图片模式/计费、官方视频准入、历史提链 Key 失败关闭隔离、Nginx与支付冲突，并运行 `docs/PRIVATE_CUSTOMIZATION_CN.md` 第 6 节的现行门禁；非官方 OpenAI 通用视频必须保持关闭。历史测试记录不能代替当前候选验证。
4. 通过 CI 或受控本机构建环境构建私有镜像。版本取自 `backend/cmd/server/VERSION`，镜像标签必须包含版本和 commit；发布摘要必须记录 manifest digest、image ID 和传输归档 SHA256。
5. Sub2API 新镜像只上传、导入或缓存，不立即替换运行容器；积分镜像可在 `points` schema 备份和旧镜像记录完成后独立更新。
6. 升级窗口按实际启用能力核验官方异步任务和批量队列；工作台同步接口不需要对象存储。旧私有媒体任务、hold及提链 Key/流水只做只读审计，不恢复旧 worker、不重跑任务、不执行自动核销/退款；候选和回滚目标均须隔离退役提链 Key。
7. 只替换镜像引用，不同时调整账号、价格、Redis、Nginx或数据库参数。
8. 上线后核对OCI revision、VERSION、health、DB/Redis、迁移、关键路由、任务终态和日志。

`2026-07-30` 与 `2026-08-01` 的 GitHub Actions 均因账户计费或支出限额在 runner 分配前终止，job 未执行任何 step；两次均改由受控本机生成标准 Docker archive，服务器只拉取/导入，不编译。Sub2API 曾切换为 `v0.1.168-339422728b2c`、`0.1.172-7fe54f0856ee` 和 `v0.1.183-52t.4`，积分服务也经历过 `v0.1.168-28e760bc8c6d`，这些只属于历史发布链。registry digest、image ID 与 archive SHA256 必须分别记录，禁止互相冒充；当前 Sub2API 为 `v0.2.1-52t.3`，`v0.2.5-52t.1` 是已发布、已缓存但尚未切换的候选，当前积分服务为 `v0.1.169-b64a0110ab2c`，精确状态以本文件第 0.14 节及链接记录为准。

当前通用部署文档包含官方 `weishaw/sub2api:latest` 示例，只适用于官方默认部署。私有生产严禁照搬该镜像引用。

### 9.1 独立生图工作台发布

1. 从完整克隆的 [`hxly520/infinite-canvas`](https://github.com/hxly520/infinite-canvas) `main` 创建变更分支；不从服务器旧 `images` 快照反向生成源码。
2. 在该仓库完成构建和测试，由 `.github/workflows/docker-image.yml` 发布 `ghcr.io/hxly520/infinite-canvas:sha-<commit>`。
3. 记录完整commit、镜像tag和registry digest；生产Compose固定使用SHA tag或digest，禁止使用 `latest`。
4. 只替换15731工作台镜像，不同时变更Sub2API、Nginx、Cloudflare或API Base。
5. 联合回归工作台同步 `/v1/images/generations`、`/v1/images/edits`、需要时的 `/v1beta/models/*`、官方支持的视频路径，并验证首页、静态资源、Image2/Gemini 请求、参考图、IndexedDB与浏览器本地素材；不再要求私有媒体代理路径。工作台同步图片不依赖对象存储。

### 9.2 独立积分系统发布与安全边界

积分系统已经完成镜像导入、同库隔离、Nginx 接入、中文双工作区、管理员用户明细、一次性历史回算、全体积分中心/签到门禁、昨日原始消费四阶梯、冲正净额展示和双精确父 Origin；当前积分服务为 `v0.1.169-b64a0110ab2c`，当前 Sub2API 为 `v0.2.1-52t.3`，`v0.2.5-52t.1` 仅完成服务器缓存。以下步骤同时是后续重部署和版本合并的强制边界，任何自动化都不得替换或重启 Sub2API。

1. 优先由 GitHub 分别构建 Sub2API 与 `points-system` 的 commit 不可变镜像，记录两者 tag、OCI revision 和 registry digest；生产机不编译。CI runner 受计费门禁时可使用受控本机构建和标准 archive，但仍须把镜像推送 GHCR 并分别记录 registry digest、archive SHA256 和服务器加载后的 image ID。
   第 2-4 步只适用于空白新环境或经审计的灾难恢复。当前生产角色、schema 和密钥均已存在，普通积分镜像更新不得重跑 bootstrap 或重新生成密钥。
2. 先对现有 `sub2api` 数据库执行一致性备份并记录 SHA256/恢复命令；由 PostgreSQL bootstrap superuser 使用全新的角色名，在同一数据库创建独立 `points` schema 和 `points_app` 最小权限角色，写池默认最多 8 条连接。新装角色对 `public.users` 只能读取 `id/email/deleted_at`，其中 `email` 仅用于登录邮箱展示。角色或 schema 已存在时脚本必须停止并转人工 ACL 审计，不得覆盖。不得创建第二个 PostgreSQL 容器。
3. 由同一 bootstrap superuser 为 `POINTS_USAGE_DATABASE_URL` 创建全新的只读账号，只授予 Sub2API `usage_logs` 所需列的 `SELECT`，并强制只读事务和最多 4 条连接；不得复用 Sub2API 写账号或自动修改共享 PUBLIC ACL。
4. 生成独立 Base64 32 字节以上的 session、launch、credit 和内部集成密钥。生产 `points.env`、bridge env 和 psql 变量文件必须为 `root:root 0600`；Sub2API 与积分服务只共享对应公约中的同一解码后字节。状态或配置 API 只能返回是否已配置、Key ID 等非敏感元数据，不得回传密钥原值；文档、Compose、shell history 和日志也不能出现真实值。
   存量生产角色不得执行第 2 步或重跑历史 username 模板。登录邮箱候选切换前，先备份并记录积分账户/快照/账本与 Sub2API 用户计数，再执行阶段 A `shared-database-users-email-upgrade.sql.example`；它只授予 `email` 并保留 `username`，断言精确双读兼容态。新镜像真实验收后执行阶段 B `shared-database-users-email-finalize.sql.example` 撤销 `username`。两阶段均须保存审计输出、复核计数不变，并拒绝整表、其他列、写权限或 PUBLIC ACL。阶段 B 后回滚必须先执行 rollback-prepare，切回旧镜像验收后再执行 rollback-finalize。
5. 运行积分迁移和只读消费查询自检后启动积分容器，再启用 Nginx 精确反代。可信代理 CIDR 必须与实际容器/loopback 网络一致；根路径返回 404。只有 `/launch` 关闭 access log，其余路径必须保留访问证据；此阶段不得修改、替换或重启现有 Sub2API 容器。
6. 当前积分中心保持 Sub2API points 全局 enabled 与积分服务 `POINTS_USER_ACCESS_MODE=all`，签到门禁也为 `POINTS_CHECKIN_ACCESS_MODE=all`；两份 preview ID 均为空。关闭 policy `enabled` 时仍自动隐藏用户入口并拒绝用户 API；签到是否可用继续由 policy 签到开关、最低昨日消费、快照、阶梯和每日次数共同决定。完整门禁配置只保存在服务端，对浏览器只返回当前用户自己的布尔能力。
   候选切换前必须从所有实际 `/points` 地址栏 URL 收集 `scheme://host[:port]`。主值写入 `POINTS_EMBED_PARENT_ORIGIN`，其他父站以逗号分隔写入 `POINTS_EMBED_PARENT_ORIGINS`；每项必须是无路径、尾斜杠、凭证、查询、片段和通配符的精确 Origin。当前生产主值为 `https://api.52token.org`，附加值为 `https://52token.org`。必须确认用户 iframe 所需的 Sub2API CSP `frame-src` 包含积分 Origin、积分响应 `frame-ancestors` 和 `img-src` 精确包含全部父站、没有冲突的 `X-Frame-Options`，并通过真实用户桌面/移动浏览器确认收到 `sub2api:points-ready`。只检查 `/launch` 或 `/app/` 的 HTTP 状态不足以发现浏览器 CSP/消息 Origin 不匹配。管理员点击“打开积分配置”必须通过 step-up 生成一次性管理员票据并在带 `noopener,noreferrer` 的新标签页打开；原设置页保持不变，禁止重新在底部嵌入管理员 iframe。
7. 验证用户/管理员角色隔离、票据一次性、CSRF、昨日消费快照、两位小数比例、最低昨日消费门槛、并发签到、三层金额上限和余额交易幂等后再开放用户 bridge。用户页、管理员页、全站明细和签到发放任务必须显示 `login_email`，不得继续返回 `username` 或无必要的 `user_id`。policy enabled 不等于签到 enabled，任何配置或镜像切换都不得隐式开启签到。
8. 经本次明确授权，policy v7 作为 v5 的等值克隆于 `2026-08-02` 当日生效；原 v5 保持不可变并于 `2026-08-03` 接管。两者均为最低昨日消费 `1 U`、每日 1 次、四档 `1%-5% / 2%-5% / 3%-5% / 4%-5%` 和三个 `NULL` 金额 cap。该次同日启用有唯一管理员审计，不改变后续策略一律次日生效的常规规则。
   个人消费积分账本的“发放时间”字段为 `awarded_at`，按 `Asia/Shanghai` 业务时间展示：`business_date + 1` 发放自然日零点加该发放日实际生效策略的 `refresh_minute`，不得在策略切换日沿用消费日或账本绑定策略，当前默认即次日 `00:05`；非消费、旧版或找不到发放日策略的记录回退 `created_at`。展示投影不得修改不可变账本。
9. 余额发放超时后只重试同一交易 UUID；未知 credit 结果禁止直接冲正，必须确认 settled 后再发起关联 debit。确定性 4xx 进入永久失败终态，由管理员检查审计后显式重试；禁止删除幂等账本后重新发放。
   Sub2API `0.1.169-1a4a690dd999` 已运行并完成 credit/reversal 审计验收，临时兼容对象已删除。以下 SQL 只作为已执行的历史操作记录，不应在日常发布中重复运行：

   ```sql
   DROP TRIGGER IF EXISTS points_credit_audit_request_body_compat ON public.audit_logs;
   DROP FUNCTION IF EXISTS public.points_credit_audit_request_body_compat();
   ```
10. Sub2API 余额缓存必须使用 Redis 用户代次保护数据库回源：失效和扣减原子推进代次，旧读取只能在代次未变化时回填。credit 已在数据库提交但余额缓存同步失败时必须返回可重试 `503`，积分发件箱继续使用原 UUID，禁止把该交易提前标为 settled。
11. `/api/internal/points/credits` 必须在应用层使用 Redis fail-close 限流，默认每分钟 120 次；限流存储异常时拒绝请求。公网 Nginx 对该精确路径的 `POST/OPTIONS` 返回 `404`，不能依赖 HMAC 作为唯一网络边界。
12. 积分系统不提供手工余额赠送或手工快照刷新 API/页面。管理员用户明细是只读聚合；发放任务只查询和操作 `checkin` 类型记录。历史基线只能在空白新 schema 首次激活时由专用运维命令执行，当前生产成功作业不得重跑。
13. 回滚入口时先关闭 Sub2API points 开关，不删除 `points` schema、快照、签到、事务发件箱或 Sub2API `points_balance_credits`。积分容器可独立停止，不能为此停止或回滚 Sub2API。
14. 同一发布记录必须包含 Sub2API/积分/工作台提交与镜像 tag/digest、数据库备份、Sub2API 与积分迁移表、Nginx 配置版本和 Cloudflare Worker 版本。

首次发布的命令记录必须能按以下模板复现，实际执行时把占位符替换为只读盘点结果。数据库密码通过权限为 `0600` 的 psql 变量文件拼接到标准输入，不能出现在命令参数、Git 或 shell history；积分运行环境文件同样必须为 `0600`：

```bash
# 备份、摘要和归档目录可读性检查；此过程不停止 PostgreSQL 或 Sub2API。
umask 077
docker exec POSTGRES_CONTAINER pg_dump -U POSTGRES_SUPERUSER -d sub2api -Fc --no-owner > BACKUP.dump
sha256sum BACKUP.dump > BACKUP.dump.sha256
pg_restore --list BACKUP.dump > BACKUP.catalog.txt

# 两个变量文件由密钥生成工具写入，内容为 psql \set 指令，权限必须为 0600。
# 模板要求全新角色并在单一事务中执行；任何 ACL 前置检查失败都会整体回滚。
cat POINTS_APP_PSQL_VARS points-system/deploy/shared-database-bootstrap.sql.example | \
  docker exec -i POSTGRES_CONTAINER psql -X -v ON_ERROR_STOP=1 -U POSTGRES_SUPERUSER -d sub2api
cat POINTS_READER_PSQL_VARS points-system/deploy/usage-reader.sql.example | \
  docker exec -i POSTGRES_CONTAINER psql -X -v ON_ERROR_STOP=1 -U POSTGRES_SUPERUSER -d sub2api

# 存量升级阶段 A：只授予 email 并保留 username；旧镜像继续可用。
cat POINTS_APP_PSQL_VARS points-system/deploy/shared-database-users-email-upgrade.sql.example | \
  docker exec -i POSTGRES_CONTAINER psql -X -v ON_ERROR_STOP=1 -U POSTGRES_SUPERUSER -d sub2api

# --env-file 用于 Compose 插值；显式导出同一路径后，service.env_file 才读取该运行时文件。
export POINTS_ENV_FILE=/absolute/path/points.env
docker compose --env-file "$POINTS_ENV_FILE" -f points-system/compose.example.yml config --quiet
docker compose --env-file "$POINTS_ENV_FILE" -f points-system/compose.example.yml pull
docker compose --env-file "$POINTS_ENV_FILE" -f points-system/compose.example.yml up -d --no-deps points-system

# 等待数据库迁移和服务健康完成，并断言域名根路径仍被拒绝。
healthy=false
for attempt in $(seq 1 30); do
  if curl --fail --silent http://127.0.0.1:POINTS_HOST_PORT/healthz >/dev/null; then healthy=true; break; fi
  sleep 2
done
test "$healthy" = true
test "$(curl --silent --output /dev/null --write-out '%{http_code}' http://127.0.0.1:POINTS_HOST_PORT/)" = 404

# 完成 login_email、角色隔离、用户 1 与非预览用户真实票据验收后执行阶段 B。
cat POINTS_APP_PSQL_VARS points-system/deploy/shared-database-users-email-finalize.sql.example | \
  docker exec -i POSTGRES_CONTAINER psql -X -v ON_ERROR_STOP=1 -U POSTGRES_SUPERUSER -d sub2api

# 若阶段 B 后需要回滚：先恢复 username 且保留 email，再切旧镜像并验收。
cat POINTS_APP_PSQL_VARS points-system/deploy/shared-database-users-email-rollback-prepare.sql.example | \
  docker exec -i POSTGRES_CONTAINER psql -X -v ON_ERROR_STOP=1 -U POSTGRES_SUPERUSER -d sub2api
# docker compose ... up -d --no-deps points-system  # 使用已记录的旧不可变镜像
# 旧镜像用户名读取验收通过后，才撤销 email 恢复历史最小权限。
cat POINTS_APP_PSQL_VARS points-system/deploy/shared-database-users-email-rollback-finalize.sql.example | \
  docker exec -i POSTGRES_CONTAINER psql -X -v ON_ERROR_STOP=1 -U POSTGRES_SUPERUSER -d sub2api
```

新环境首启固定 `POINTS_USAGE_RECONCILE_DAYS=1`。自动调度在策略未启用时不访问 `usage_logs`，只幂等写入零值成功就绪标记；仍须在启动前只读记录昨日行数、表/索引大小、活动连接、长事务、磁盘余量，并在低峰审阅聚合查询 `EXPLAIN`。只有确认资源余量后才可把回算窗口恢复为默认 7 天。当前生产已完成历史基线，普通镜像更新只运行嵌入迁移和日常调度，禁止重跑历史命令。`pg_restore --list` 只证明归档目录可读，不等于可恢复性验证；完整 `pg_restore --clean --if-exists --create` 必须在服务器外或隔离演练实例执行，禁止直接在生产库试恢复。

### 9.3 exact-root 公开首页发布

未登录 Vue `/home` 随 Sub2API 候选镜像发布，但域名根路径 `/` 与 `/index.html` 由宿主 `/home/api/sub2api-deploy/public/index.html` 提供，二者必须分别处理：

1. 先运行前端静态页面契约测试，确认页面无脚本、无表单、无外域资源，且不出现具体国外模型或商业中转宣传名称。
2. 记录仓库 `deploy/public-landing/index.html` 的 SHA256，在宿主同目录备份当前文件。
3. 以同目录临时文件写入并执行原子 rename，保留原属主和权限；不 reload Nginx，不重启 Sub2API。
4. 分别核对仓库文件、宿主文件、`https://52token.org/` 与 `/index.html` 响应体 SHA256。任一不一致立即恢复备份。
5. 新页面通过同源 `GET /api/v1/settings/logo` 使用后台上传 Logo；该接口已随生产 `f79803bb73d6` 上线。每次独立发布 exact-root 前仍须验证接口响应，并保留 `/logo.svg` 回退，避免后台未配置或异常 Logo 时出现空白品牌位。

## 10. 回滚边界

- 回滚必须使用事先记录的不可变镜像digest，不能只依赖可变tag。
- 回滚应用前确认新迁移是否向后兼容；forward-only迁移不能靠切回旧镜像自动撤销。
- 登录邮箱阶段 B 完成后，旧积分镜像回滚前必须先执行 ACL rollback-prepare；旧镜像验收前不得执行 rollback-finalize。阶段 A 或 rollback-prepare 的双读状态是限时兼容窗口，不是最终最小权限状态。
- 数据库恢复属于单独操作，必须先验证备份可恢复性。
- Redis状态不作为唯一业务事实源，但后缀异步图片和队列状态会受Redis持久化影响。
- Cloudflare Worker、Nginx和15731 `infinite-canvas` 工作台各有独立版本与回滚物，Sub2API镜像回滚不会同步回滚它们；旧服务器 `images` 快照不是工作台回滚物。
- `194_link_cards.sql`、旧迁移历史、幂等和资金流水只审计保留。回滚目标必须继续拒绝历史 `key_type=link` Key，禁止重新开放额度卡、接回普通 Key 认证/余额结算、删除旧表/流水或直接把储备余额加回创建者；未知生产旧 Key/在途状态须先由维护者只读核验。

## 11. 仓库外依赖

以下状态无法仅从服务器源码仓库确认，交接时必须另行提供只读访问或证据：

- Cloudflare Worker代码版本、Routes、KV/R2绑定、WAF和Cache Rules。
- Docker registry中的不可变digest和历史镜像保留策略。
- `hxly520/infinite-canvas` 的分支保护、CI结果和镜像digest；Sub2API仓库只记录跨仓库契约，不复制工作台源码。
- 服务器外快照、数据库备份及恢复演练记录。
- 活动 Nginx、Cloudflare、积分父站 Origin 和前端配置是否始终只引用 `52token.org` 系列；历史备份中的淘汰域名记录不得恢复到活动链路。
- 63个未被Compose引用的环境变量哪些仍是期望配置。

## 12. 凭据规则

- SSH密码、私钥、API Key、数据库密码、支付密钥、Worker Secret和证书私钥永不进入Git。
- 积分 session、launch、credit、bridge 和数据库角色密钥只保存在仓库外 `root:root 0600` 文件中；所有配置/状态 API 只返回是否配置和 Key ID 等元数据，禁止回传原值。
- 文档可记录主机、端口、镜像、commit、非敏感路径和“密钥已配置”状态。
- 任何包含原始环境变量、日志、数据库行或 `nginx -T` 全量输出的文件都不得提交。
- 凭据发生轮换时，只更新外部密码管理系统；本文档不记录旧值或新值。

## 13. 渠道监控定时开关（2026-08-21）

- 服务器已有脚本 `/home/api/sub2api-deploy/sub2api-monitor-switch/sub2api-monitor-switch.sh`，源码归档在 [`deploy/sub2api-monitor-switch/`](../deploy/sub2api-monitor-switch/)。脚本写入同一 Sub2API 数据库的 `settings.channel_monitor_enabled`，只控制渠道监控/探测任务，不修改 `channels.status`，也不关闭模型请求入口。
- 服务器时区为 `Asia/Shanghai`。root crontab 安装两条幂等任务：每天 `00:00` 执行 `off`，每天 `08:00` 执行 `on`；脚本自身使用锁目录防止并发执行，日志写入 `/var/log/sub2api-monitor-switch.log`。
- 当前生产容器、PostgreSQL、Redis 和 Nginx 不需要因该定时任务重启或 reload。检查命令：`sub2api-monitor-switch.sh status`、`crontab -l`、`tail -n 50 /var/log/sub2api-monitor-switch.log`。
- 若后续需求改为“关闭所有渠道请求”，必须另行设计 `channels.status` 的状态快照、缓存失效和人工恢复边界，不能复用本脚本。
