# 52Token 当前二开清单

当前候选 0.2.34-52t.1 基于官方 v0.2.34（73c6954c498473e98a166d2143d5653dae8458d3）。发布和实际运行版本以 Git 与运行态证据为准。

| 范围 | 保留契约与代码 |
| --- | --- |
| 可盈支付 V2 | backend/internal/payment/provider/keyingpay.go 及最小的 provider 注册、支付回调、订单快照/恢复和后台配置。复用官方订单、支付通道、充值余额与审计表；不改官方表结构或通用支付账务模型。必须覆盖支付回调验签、重复通知幂等、实付与入账、退款和查单。见 [通道说明](../deploy/KEYINGPAY_V2.md)。 |
| 独立生图工作台 | infinite-canvas 独立仓库和容器；同源通过 image.52token.org 使用 Sub2API 官方同步图片生成、编辑接口。回测生成、预览和下载；Sub2API 升级不更换工作台容器。 |
| 52Token 首页与帮助 | deploy/public-landing/、deploy/public-help/ 和对应 Nginx include；SPA 首页 frontend/src/views/HomeView.vue，静态页读取最小的站点 Logo 图片端点。不改登录后的常规管理导航。静态页在宿主单独发布，更新 Sub2API 镜像不会替换线上 /help/。 |
| 用户 API Key 智能路由（本地开发，待验收/上线） | 每把 Key 可配置最多 4 个有序备用标准按量组；当前已接入非流式 Chat/普通 Responses 的安全失败切换、分组+模型冷却恢复和动态分组校验。流式、图片/视频/音频/embeddings 等不走此路由；最终成功请求沿用实际分组原生映射与计费，目标是只结算一次。尚未构建、部署或生产验收。详见 [智能路由开发规格](API_KEY_SMART_ROUTING_CN.md)。 |

## 后续版本升级

1. 确定并记录官方 Tag 和提交，以官方代码为基线，只合并上表的必要差异。其他业务逻辑及 `backend/ent`、`backend/migrations`、`backend/internal/repository/migrations_runner.go` 跟随官方。
2. 保留存量密钥在鉴权和计费中的隔离，验证空库与存量库都符合预期。未经单独审批和验证，不移除隔离机制；不把安全兼容处理列作二开功能。
3. 核对前端依赖的安全修复及私有 GHCR 发布校验，执行官方质量检查和上表的功能回归。生产操作按 [发布手册](PRIVATE_RELEASE_RUNBOOK_CN.md) 执行。
4. 对外升级说明只报告本次版本、当前保留项和本次实际变更。
