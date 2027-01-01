# Sub2API 私有维护入口

主线跟随 [官方仓库](https://github.com/Wei-Shaw/sub2api)，当前发布候选 0.2.34-52t.5 基于官方 v0.2.34（73c6954c498473e98a166d2143d5653dae8458d3）。智能路由 V2 按原生组内换号优先、按序换组；输出或已有计量后停止，受理不明仅对符合条件的无状态纯文本限额外一次。版本文件、分支或 CI 通过不等于已发布或已上线。

现行功能范围见 [二开清单](docs/PRIVATE_CUSTOMIZATION_CN.md)，发布见 [上线手册](docs/PRIVATE_RELEASE_RUNBOOK_CN.md)。后续升级说明只列现行保留项与本次变更；历史资料按实际运维需要查阅。

- 只在可盈支付 V2、独立 infinite-canvas 接入、52Token 首页和帮助、[用户 API Key 智能路由](docs/API_KEY_SMART_ROUTING_CN.md)范围内维护私有功能。存量密钥的鉴权与结算隔离是数据保护要求，未经专门审核与验收不得移除。
- 其余业务逻辑和表结构、迁移跟随官方。超出保留清单的功能变更须单独立项。
- 不修改或重命名任何已发布 SQL，不重写已发布 Tag，不修改生产迁移历史。数据库归档与生产变更另行审批。
- 从维护仓库 main 建 codex/ 分支，明确记录官方 Tag 和 commit。涉及支付、余额、PostgreSQL、Redis、Nginx、Cloudflare、域名或容器的生产操作，单独审查、备份和获得授权；不在生产做构建。
- 每次变更跑官方质量检查与保留功能回归。先出草稿 PR，确认隔离 PostgreSQL / Redis 实测有独立 PASS、不是跳过；定制 Release 和手动换容器不因推送分支自动执行。禁止记录生产凭据与用户明细。
