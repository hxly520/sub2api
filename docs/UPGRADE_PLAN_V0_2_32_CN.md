# Sub2API v0.2.32 私有兼容升级计划

> 状态截至 2026-12-27：用户已批准并执行本方案。官方源码已合并、PR #26 已合入、Release run `52088786477` 全部通过，私有 Release `v0.2.32-52t.1` 和 GHCR 镜像已发布；服务器镜像缓存与生产切换仍由维护者单独执行。

## 1. 目标与来源

- 官方目标：Sub2API `v0.2.32`，官方 peeled commit `998890b2d8841464191cea06a297b27d39adb2f6`，官方 tag 日期 `2026-12-22`。
- 私有升级起点：`c71d52df17f8adf5e81df8c4c833a502f118d775`（升级前 `origin/main`）。
- 官方/私有共同基线：官方 `v0.2.29` peeled commit `b0d97176144fddc6e860a011bb43e10397650165`。
- 候选分支：`codex/upgrade-v0.2.32-52t`；拟用私有版本与 tag：`0.2.32-52t.1` / `v0.2.32-52t.1`。
- 官方上游当前 `main` 比 `v0.2.32` 更新，但本轮目标是官方最新正式 Release tag `v0.2.32`，不把未发布的 main 开发提交混入已批准版本。

## 2. 合并优先级与保留范围

### 官方实现优先

网关、协议转换、模型/账号选择、计费、缓存、重试、故障切换、上游响应处理、登录与普通管理功能采用官方 `v0.2.32` 结构和行为。私有代码不能替代或平行实现官方核心路径；仅在官方入口保留明确的既有产品约束和回归测试。

本次合入的官方重点包括 Claude Opus/Sonnet 5.6 与 Bedrock 全球推理/新定价、组合分组无可用账号错误响应、Kimi/智谱/MiniMax 模型目录与兜底定价、MiniMax 国内站额度解析，以及 Codex OAuth、Responses 参数兼容、连通性检测和前端并发状态修复。`kimi-k3` 缓存写入计价与 Kimi/GLM 兜底价格按官方新定义；不据此追改历史账单。

### 继续保留的私有功能

- 同库积分/签到桥接、管理员策略与入口；积分服务仍是独立容器，不属于本次 Sub2API 镜像发布。
- 首字 Token/TTFT 采集与调度画像；不改变官方重试边界，不因 TTFT 记录增加上游重放。
- Codex `x-codex-turn-state` 单值 48 KiB 限制及对应反向代理响应头缓冲契约。
- KeyingPay V2（可盈支付）签名、金额校验、幂等回调、查询与退款适配。
- 现有未登录首页/帮助与导航的 Sub2API 侧契约。宿主静态首页/帮助资产不由此容器镜像更新。
- 部署服务环境文件及官方 `ExecReload` 兼容。
- 分组生图开关保留现状：官方迁移 `246_enable_gemini_image_generation_groups.sql` 文件和 checksum 不变；只对精确文件名和已审查 checksum 保留现有 true/false 配置，未知 checksum 失败关闭。
- 历史已执行迁移按完整文件名及 checksum 管理，不重命名或改写。

### 明确不保留/不改变

- 提链与额度卡产品已从当前运行时代码、路由、前端和部署入口移除，不随本次恢复。`194_link_cards.sql` 只作历史审计且由 runner 按完整文件名跳过；既有数据库表/历史流水不删除、不重新应用、不自动退款。
- 生图工作台 `infinite-canvas`、积分容器及其他服务不属于本次交付；不重建、不替换、不重启。
- 图片/视频 API 行为遵循官方版本；不恢复私有图片代理、私有视频路由或私有媒体冻结/核销逻辑，也不改独立工作台代码。
- 生产数据库、Redis、Nginx/Cloudflare、Compose 文件、域名、容器均不由本次源码升级自动修改。

## 3. 数据库与部署兼容

- 官方唯一新增迁移：`backend/migrations/253_group_image_price_8k.sql`，以 `ALTER TABLE ... ADD COLUMN IF NOT EXISTS` 添加 `groups.image_price_8k`，属于前向加法迁移。镜像启动会按项目迁移机制处理；必须先在隔离 PostgreSQL 验证新建库/既有库的幂等与启动兼容。
- 合入 `Ent` schema/生成代码与前端 8K 图片价格字段，不能拆成仅后端热补丁。
- 发布策略固定为 `image-update-required`：不得用后台二进制在线热更新代替镜像升级。
- 当前在线更新器是官方实现，仓库常量 `githubRepo` 指向 `Wei-Shaw/sub2api`，只解析官方 Release；私有 Release 不会通过后台更新按钮自动取得。私有更新沿用私有 annotated Tag → 全量质量/安全门禁 → Full Release/双架构 GHCR → 人工 Compose 切换。

## 4. 发布验收与边界

1. 完成源码 diff 复核，确认迁移 checksum、提链退役、积分/KeyingPay/TTFT/48 KiB/首页帮助边界未回退。
2. 本地/CI 运行后端测试与 vet、前端 lint/typecheck/Vitest/build、积分桥接和隔离 PostgreSQL 迁移回归、依赖安全扫描。
3. 先把候选分支推至私有仓库并建立 PR；PR/默认分支 checks 全绿后，再从精确提交创建 annotated tag `v0.2.32-52t.1`，tag message 带 `[image-update-required]`。
4. 只运行完整 Release workflow（`SIMPLE_RELEASE=false`）；校验 checksums、tag/source commit、OCI revision 与 GHCR 双架构 manifest digest。
5. 由发布自动化准备并缓存 Sub2API 镜像；不在服务器构建镜像、不运行 Compose、不替换容器。用户手工切换后再按独立清单检查服务状态。

## 5. 本轮完成与待执行

- 首次 PR 安全扫描发现前端依赖 axios 与 es-toolkit 两项 high advisory。已将 axios 锁定为 1.22.0，并将 es-toolkit 精确覆盖为 1.53.1；按 GitHub Advisory API 公布的修复版本处理。用 npm 官方 registry 做的本地 pnpm audit 当前不再报告这两项；剩余 xlsx high advisory 已有仓库审查例外，异常清单校验通过。新提交仍须重新通过 GitHub frontend-security。

| 项目 | 当前状态 |
| --- | --- |
| 官方正式版本与目标 commit | 已核实为 v0.2.32 / `998890b2d8841464191cea06a297b27d39adb2f6` |
| 本地官方合并与冲突 | 已完成合并暂存；未提交 merge commit |
| 合并 diff/二开边界最终复核 | 已完成；官方核心优先，私有保留边界按本文档执行 |
| 后端/前端/积分/迁移/安全门禁 | 已完成；Release run `52088786477` 全部 job success |
| PR 与 GitHub Actions | PR #26 已合入；Release run 52088786477 全部 job success |
| 私有 annotated Tag/Release | v0.2.32-52t.1 已发布（预发布） |
| GHCR 双架构镜像/digest | GHCR `sha256:2cf908526b3bba418a60114fffa07effecc3766c8ec060118fa5e3c85adc3404` |
| 服务器只读镜像缓存 | 待执行；本任务未连接服务器 |
| 生产容器切换 | 不由本任务执行，留给用户手动操作 |
