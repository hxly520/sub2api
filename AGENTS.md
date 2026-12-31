# Sub2API 私有维护入口

主线跟随 [官方仓库](https://github.com/Wei-Shaw/sub2api)，当前清理基线是官方 v0.2.32（998890b2d8841464191cea06a297b27d39adb2f6）。候选版本为 0.2.32-52t.2；版本文件、分支或 CI 绿灯不等于发布、上线或完成数据库清理。

现行功能范围见 [二开清单](docs/PRIVATE_CUSTOMIZATION_CN.md)，发布见 [上线手册](docs/PRIVATE_RELEASE_RUNBOOK_CN.md)，现有数据库的只读核对、归档和退役见 [数据库手册](docs/DATABASE_RETIREMENT_CN.md)。

- 仅保留可盈支付 V2、独立 infinite-canvas 接入、52Token 首页和帮助。保留旧密钥的鉴权和结算隔离是数据保护，不是产品功能；直到完成数据库退役验收才能移除。
- 后端协议、选号、重试、缓存、通用计费、媒体实现和官方表结构/迁移跟随官方。不得借维护恢复已取消的业务、旧路由、私有网关和后台设置。
- 不修改或重命名任何已发布 SQL；不重写已发布 Tag，不修改生产迁移历史。私有旧 SQL 从候选装载路径移除，原样保存在发布 Tag。不要认为移除源码会删除生产库对象。
- 从私有 main 建 codex/ 分支，明确记录官方 Tag 和 commit。涉及支付、余额、PostgreSQL、Redis、Nginx、Cloudflare、域名或容器的生产操作，单独审查、备份和获得授权；不在生产做构建。
- 每次变更跑官方质量检查与保留功能回归。先出草稿 PR；私有 Release 和手动换容器不因推送分支自动执行。禁止记录生产凭据与用户明细。
