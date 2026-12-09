# v0.2.28 升级方案与用户确认（2026-12-08）

## 已确认范围

用户先确认保留官方出字前 reset/EOF 重试行为，不增加私有开关；随后确认二开生图/视频适配回官方，并明确接受“图片适配官方接口，非官方视频链路停用”。本记录覆盖此前保留私有媒体冻结、统一 OpenAI 视频接口和 video 图片代理的旧方案。

- 精确官方正式版：`v0.2.28`，annotated tag object `1ba895e11553de878f6a1f2af02f9293b5687a4b`，peeled commit `aa5d53fe81509314f371d53e3b3aa6495ac88b00`；Release ID `472081916`，2026-12-07 17:49:17 北京时间发布。
- 精确私有起点/只读生产 revision：`731bc2546c4d272ff03bbd63aecc2c13d44a0f03`，`0.2.24-52t.1`；共同官方基线 `5c2982a81b46e2142d0143d2f83c1ce9c4da1d24`。
- 分支 `codex/upgrade-v0.2.28-52t` 从上述私有起点创建，合并精确官方提交，保留双亲 ancestry；拟版本 `0.2.28-52t.1`。不跟随移动的 upstream/main。

## 保留的二开

1. 同库独立积分/签到服务、Sub2API 桥接、管理员/用户隔离、次日策略、开关、幂等余额发放；不替换积分容器。
2. 真实 TTFT/首字优化和失败样本隔离；不以慢首字为由增加私有请求重放。
3. Codex `x-codex-turn-state` 单值 48 KiB 保护。
4. KeyingPay V2 可盈支付验签、金额核验、回调幂等、查询及退款。
5. 当前首页、帮助、Logo、导航和嵌入契约；不覆盖宿主静态首页/帮助资产。
6. 提链/额度卡继续退役，历史 Key、缓存和资金来源失败关闭，旧迁移与账本只留审计。
7. 历史迁移 filename/checksum 不改；194 退役及 246 保留 true/false 配置的精确例外保持。

## 回归官方的媒体功能

- 图片同步、异步、编辑、批处理、计费、限额和供应商适配均按官方 v0.2.28。
- 工作台改用官方同步 `POST /v1/images/generations` 与 `/v1/images/edits`，不依赖默认关闭的对象存储/异步任务；不再发送私有 `async:true` 并轮询原 endpoint/{id} 协议。
- 新图片结果不再强制转成 `video` 域 `/v1/image-content/*`；工作台默认 Base64，原生安全 URL 仅兼容。官方 URL→Base64 账号开关按官方实现，不擅自写生产账号 extra。
- `/v1/videos` 采用官方 Grok/Composite 入口；OpenAI 分组的私有通用 MiniMax/Sora/Veo 等链路停用。Seedance 使用官方自身接口与官方后扣费，不能用模型名称绕过平台准入。
- 不再创建私有 media_balance_holds/media_generation_tasks，不再启用私有任务清算 worker 或视频代理签名；历史表/记录与原 SQL 保留，不能复活旧任务、重新扣费或批量退款。
- 官方 batch 仍使用 `users.frozen_balance`，不可因私有媒体退役清零该列或移除官方 batch 冻结。
- 旧图片恢复后端提交 `ee7b131eb` 保留在独立分支供审计，不 cherry-pick 其私有 delivery 实现进入本候选。工作台图片恢复在 `07e2b4c` 上做官方同步图片接口兼容，不升级工作台上游版本；生产 `image_storage.enabled` 未设置（官方默认关闭），本次不新增对象存储依赖或改生产配置。

## 已披露的官方行为

- reset/EOF 额外一次重试预算按每次 Forward 调用，不是整个下游跨账号请求全局一次；Responses image_generation 工具也未被排除，仍可能有重复上游成本。用户选择保持官方。
- Chat→Anthropic 默认 ephemeral 缓存控制；无效 previous_response_id 明确失败；真实 usage 按官方解析。历史 kimi-k3 零 usage 不视为自动全修复，不估算/追扣。
- 订单过期补单/暂缓到期与 KeyingPay 金额和幂等联测。

## 迁移与交付

新增官方 `243_ollama_cloud_channel_monitor_provider.sql`，TrimSpace SHA256 `6d5c11e66f256cda8bd9faa0ae57cf30f06f62beb9341490a54e81e93c81cf5c`。仅扩展 CHECK，仍有 DDL 锁；先隔离 PostgreSQL 测试。同号按完整文件名共存，不改生产库试跑。

沿用私有 PR、精确 annotated tag、同 tag 质量/安全门禁、full Release/GHCR（`SIMPLE_RELEASE=false`），发布策略 `image-update-required`。核验归档、digest、OCI revision 后只缓存 Sub2API 镜像，由用户手工替换主容器。服务器不构建，不替换积分等无关容器；工作台仅本次批准的图片协议兼容另列验收。生产预览、生成或付费测试须单独记录，fixture 测试不能代替生产验收。

各阶段及生产只读盘点见 `RELEASE_V0_2_28_52T_1_CN.md`。没有命令/CI/镜像证据均保持 pending。
