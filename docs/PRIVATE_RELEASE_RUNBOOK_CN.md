# 52Token 发布与人工切换

官方源：Wei-Shaw/sub2api；定制代码及镜像：hxly520/sub2api。当前候选 `0.2.34-52t.5` 基于官方 v0.2.34（`upstream-v0.2.34`，`73c6954c498473e98a166d2143d5653dae8458d3`）。本次完善 [API Key 智能路由](API_KEY_SMART_ROUTING_CN.md) 的同组容灾、长任务终态、冷却回切与计费保护。分支、PR、镜像发布均不会自动切换生产容器。

## 合并与发布前检查

每次记录官方 Tag 和提交；升级说明只列 [二开清单](PRIVATE_CUSTOMIZATION_CN.md) 的现行功能和本次实际变更。先提草稿 PR，在仓库根目录核对：

```sh
git merge-base --is-ancestor upstream-v0.2.34 HEAD
git diff --check upstream-v0.2.34
git diff --stat upstream-v0.2.34 -- backend/migrations backend/ent backend/internal/repository/migrations_runner.go
git diff --exit-code v0.2.34-52t.4 -- backend/migrations backend/ent backend/internal/repository/migrations_runner.go
```

- **迁移**：相对官方保留 API Key 有序备用组字段、对应 Ent 代码和迁移 256；.5 相对 .4 没有新增数据库变更，最后一条命令应无差异。用隔离的真实 PostgreSQL 空库和经批准恢复的存量库分别验证启动迁移、旧 Key 空列表、创建/更新/清除备用组、存量密钥隔离与普通结算。已执行的 256 不手工重跑或改写。
- **回归**：执行官方 Go 单元与集成测试、lint、前端类型检查、关键 Vitest、构建及依赖安全检查，逐项回归 [保留功能](PRIVATE_CUSTOMIZATION_CN.md)。另按 [路由回归清单](API_KEY_SMART_ROUTING_CN.md#回归检查) 记录流式提交前可切换、提交后不重放、受理不明仅符合条件的纯文本最多额外一次、续接归属、媒体隔离、按模型回切、实际分组定价及 RPM 计数。只在隔离环境模拟上游故障和扣费。
- **必查证据**：草稿 PR 最终提交的 CI/test 中，独立 PostgreSQL / Redis 步骤应出现 `--- PASS: TestSmartRouteBilling_FallbackReplayChargesOnce`，并检查完整集成套件、前端和安全扫描。跳过、缺失或仅编译不是通过。记录实际提交、测试链接、首字耗时和扣款差异后再决定是否进入灰度。

## 发布、人工切换与回滚

1. **发布审批**：确认目标提交中的 `backend/cmd/server/VERSION` 为 `0.2.34-52t.5`。批准后才在该提交上创建并推送附注标签 `v0.2.34-52t.5`。推送该标签会触发 Release；手动触发时也须指定精确附注标签，`dry_run` 仅验证、不发布。禁止移动已有标签。
2. **核验制品**：检查 Release 对标签、提交、版本、主线关系、CI 和安全检查的验证结果。核对 `ghcr.io/hxly520/sub2api:0.2.34-52t.5` 的 OCI revision 与标签提交一致，记录目标架构和不可变摘要。私有版本不更新 `latest` 或主、次版本别名。
3. **切换审批**：先核对当前运行版本、上一版摘要、Compose、备份可恢复性和数据库兼容性。维护者获单独授权后，仅用已核验的镜像替换 Sub2API；沿用生产 Compose、变量和挂载，不用官方示例覆盖。生产不构建，不联动升级生图工作台、PostgreSQL、Redis 或 Nginx。切换后仅做批准的只读核对和健康检查，记录实际运行摘要。冷却状态不跨进程保留，新进程会重新从主组开始。
4. **回滚**：若出现重复入账、越权切换、串流或用量丢失，停止灰度。由密钥所有者清空备用组可单独停用该密钥的智能路由；整版回退目标为已核验的 `.4` 制品。出现异常时按批准的方案切回已验证兼容的上一版镜像和 Compose，核对运行摘要与健康状态。保留备用组配置、迁移历史和新增交易，不删列、不以恢复旧库代替应用回滚；已隔离组件保持隔离。发布、生产切换和数据库归档分别审批和记录。

静态首页和帮助页均由宿主 Nginx 提供，换镜像不会同步。仅在另有静态页变更、独立审核并备份后，将 deploy/public-landing/index.html 和 deploy/public-help/index.html 分别原子替换到已有 document root，核对内容校验和、两页入口和两域名；不重启其他容器。

### 存量环境的一次性上线检查

从旧生产版本首次通过 Compose 人工切换到 0.2.32-52t.2 时（本次升级不重复执行），先查阅 [数据库预检与历史归档手册](DATABASE_RETIREMENT_CN.md)，按常规审批流程验证备份恢复、账务和隔离状态。这是一份一次性运维说明，不并入后续功能升级清单；数据库归档另行审批。
