# 52Token 发布与人工切换

- 官方源：Wei-Shaw/sub2api；私有代码及镜像：hxly520/sub2api。当前发布候选 0.2.34-52t.3（新增 API Key 智能路由并修正空备用组持久化）；分支或 PR 不会变更生产镜像。
- 每次明确记录官方 Tag 和提交；升级说明只列 [二开清单](PRIVATE_CUSTOMIZATION_CN.md) 的现行功能和本次实际变更。本次基线为官方 v0.2.34（`upstream-v0.2.34`）。本次唯一有意新增的数据库结构是 API Key 有序备用组字段及迁移 256；检查其余 schema/迁移改动与官方更新基线一致：

      git merge-base --is-ancestor upstream-v0.2.34 HEAD
      git diff --check upstream-v0.2.34
      git diff -- backend/migrations backend/ent backend/internal/repository/migrations_runner.go

- 测试：官方 Go 单元/集成测试、前端类型检查/构建与依赖安全检查；本次另回归 API Key 备用组数量与权限校验、请求失败切换、按模型恢复、媒体/流式不切换及成功 usage 只结算一次。保留功能继续按 [二开清单](PRIVATE_CUSTOMIZATION_CN.md) 回归。真实 PostgreSQL 同时验证官方空库和已还原的生产备份，确认存量密钥隔离与普通结算均正常；生产仅做批准的只读核对和健康检查。
- 发布：审批后使用与 `backend/cmd/server/VERSION` 一致的附注标签 `vX.Y.Z-52t.N`；Release 工作流检验精确 Tag、CI、安全、OCI revision 和摘要。私有版本只推精确版本标签，不更新 `latest` 或主、次版本别名。0.2.32-52t.2 使用 Compose 人工切换；后续按每个版本的构建及部署兼容性选用更新方式。
- 生产：仅由维护者用不可变 tag/digest 更换 Sub2API，不升级生图工作台、PostgreSQL、Redis 或 Nginx。使用当前生产 Compose 文件，不用仓库官方示例覆盖生产变量、挂载和已有配置。
- 静态首页和帮助页均由宿主 Nginx 提供，换镜像不会同步。独立审核并备份后，将 deploy/public-landing/index.html 和 deploy/public-help/index.html 分别原子替换到已有 document root，核对内容校验和、两页入口和两域名；不重启其他容器。
- 回滚：先确认上一版镜像、Compose 和当前数据库兼容，保留线上新增交易，已经隔离的组件保持隔离。镜像发布、生产切换和数据归档应分别记录和审批。

### 存量环境的一次性上线检查

从旧生产版本首次切换到 0.2.32-52t.2 时（本次升级不重复执行），先查阅 [数据库预检与历史归档手册](DATABASE_RETIREMENT_CN.md)，按常规审批流程验证备份恢复、账务和隔离状态。这是一份一次性运维说明，不并入后续功能升级清单；数据库归档另行审批。
