# 52Token 发布与人工切换

- 官方源：Wei-Shaw/sub2api；私有代码及镜像：hxly520/sub2api。当前候选 0.2.32-52t.2，生产旧版不因本清理分支或 PR 更新。
- 精确基线：官方 v0.2.32。提交前检查核心数据库不变：

      git diff --exit-code v0.2.32 -- backend/migrations backend/ent backend/internal/repository/migrations_runner.go
      git diff --check v0.2.32

- 测试：官方 Go 单元/集成测试、前端类型检查/构建与依赖安全检查；重点验证可盈验签、回调去重、余额/退款、旧密钥隔离、上线前后支付订单和核心调用。真实 PostgreSQL 必须同时验证官方空库和已还原的生产备份；不得在生产账号上发起测试支付、图像任务或余额发放。
- 发布：审批后用与 backend/cmd/server/VERSION 一致的 annotated Tag vX.Y.Z-52t.N；Release 工作流检验精确 Tag、CI、安全、OCI revision 和摘要。不要用在线二进制更新替换本次涉及模块退役的容器版本；保留既有 Compose 手动升级方式。
- 生产：先完成 [数据库退役预检](DATABASE_RETIREMENT_CN.md)。仅由维护者用不可变 tag/digest 更换 Sub2API，不升级生图工作台、PostgreSQL、Redis 或 Nginx。使用当前生产 Compose 文件，不用仓库官方示例覆盖生产变量、挂载和已有配置。
- 静态首页和帮助页均由宿主 Nginx 提供，换镜像不会同步。独立审核并备份后，将 deploy/public-landing/index.html 和 deploy/public-help/index.html 分别原子替换到已有 document root，核对内容校验和、两页入口和两域名；不重启其他容器。
- 数据库退役单独进行。没有离线恢复演练、依赖列表和双方对账，不执行生产 DDL。不要将发布 Tag、镜像生成、生产切换或数据库归档混为一个状态。
- 回滚：归档/清理前使用上一个已核验镜像或 Compose；若曾停用余额发放，回滚时保持该组件隔离，禁止旧奖励重试。若已清理历史表或角色，不得直接让旧镜像加载缺失对象，按数据库手册审查恢复并隔离退役路由。
