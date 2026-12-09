# 图片交付恢复调查记录（2026-12-08；旧方案已被当前决策取代）

> **现行决策（2026-12-08）**：本调查记录中的恢复补丁、异步工作台接入方案、video/image-content 代理行为和测试只描述当时的旧工作分支，均不作为当前实现指令。Sub2API 媒体按官方 v0.2.28 行为；工作台图片使用官方同步 `POST /v1/images/generations` 与 `/v1/images/edits`，不依赖对象存储；非官方 OpenAI 通用视频链路停用。私有媒体冻结/核销、签名 URL 与 Worker 规则仅为退役历史，保留本文证据供审计，不进入当前候选。当前方案与交付状态以 `UPGRADE_PLAN_V0_2_28_CN.md`、`RELEASE_V0_2_28_52T_1_CN.md` 为准。

## 状态与批准边界

历史工作分支曾提出恢复图片原始交付。本文件记录当时本地修复及只读取证，**不代表当前代码已合并或生产已上线**；本轮确认的工作台接入方式为官方同步 API。没有收费生图、数据库写入、修改生产开关或重启容器。现行升级边界见 [v0.2.28方案](UPGRADE_PLAN_V0_2_28_CN.md)。

**旧方案记录（已取代）**：当时方案曾继续使用现有 image 端点、优先 Base64，并保留全局 `video_proxy`/Worker。当前候选不依赖私有视频下载域交付工作台图片；官方同步图片响应由工作台直接消费，异步对象存储不是工作台前置条件。视频只保留官方支持的行为，非官方通用 OpenAI 视频适配停用。

## 故障事实

- 用户提供的失败请求是 `GET video域 /v1/image-content/[签名]`，HTTP502，发生在图片交付而非视频创建。
- 前次对同一现有结果只读探测：原图片GET200、PNG、2,952,591bytes，代理返回Cloudflare403。原先502与复测403不等于确认同一CF规则；HEAD404不代表GET不存在。
- 12月7日上午所查两笔usage/核销各一次，没有两笔重复核销或未清冻结证据。晚间结果URL不是上午原链接的重放证据。
- 下载失败不自动退款、不追扣、不重POST生图；已结算但交付失败与生成失败不是同一资金终态。

## 旧分支本地修复记录（仅审计；不代表当前候选）

### Sub2API

- `backend/internal/service/openai_image_delivery.go`：同步生成/编辑、SSE和异步已存结果共用原生交付；公开签名URL保持原字节，不再强制改写到video。
- 保留公开地址校验、私网限制、未知供应商URL元数据清理及no-store；已有非空 `b64_json` 时失效的可选URL不阻断图片数据。
- 官方回填实现不改：20MiB/图、60秒、内容嗅探和重定向/私网防护；显式 `response_format=url` 不回填。
- 资金、冻结/核销、积分、视频、重试和迁移没有变化。

### 工作台

- 固定档位模型不再强制URL，默认b64_json，保留尺寸、比例和编辑字段；尊重用户显式URL设置。
- 解除图片video域白名单；结果GET不带API Key、Cookie或Referer。
- 下载解码成功后才标记可预览；下载失败可重试同一结果，不重新生成收费。
- 本地持久化失败保留即时预览/下载，区分网络交付与浏览器存储失败。
- 视频服务、通用readImageMeta和浏览器历史数据格式不改。

## 旧分支回归证据（仅说明当时测试内容，不替代当前同步接口验证）

Go1.27.4：

```text
go test ./internal/service ./internal/handler -run '(Image|MediaGeneration|OpenAIMedia|VideoEdge)' -count=1 -timeout=180s
EXIT0; service6.651s; handler0.304s
go test ./internal/util/urlvalidator -count=1 -timeout=60s
EXIT0; 0.579s
```

日志在工作区 `output/diagnostics/image-restore-backend-focused-20261208-r2.log` 和 `image-restore-urlvalidator-20261208.log`。首轮DNS用例受本机代理合成解析影响，保留失败证据；最终用取消Context的确定性模拟通过。异步结果测试未调用上游。

工作台 `typecheck`、Node24.22.3生产构建（8675modules）及diff检查通过。11/11项无收费Chrome fixture回归通过：默认/固定档位生成与编辑、Base64优先、显式URL、异步只创建一次、凭据URL拒绝、PNG严格解码、下载无凭据、HTTP/解码错误区分、IndexedDB成功及失败保留内存图片。页面交互模拟502后重试下载仅有1次生图POST、2次图片GET，没有第二次生成。结果在工作区 `output/diagnostics/image-workbench-regression-result.json`，脚本 `image-workbench-regression.mjs`；不代替生产验收。

## 生产只读快照（2026-12-08 21:30–21:34，北京时间）

| 服务 | 镜像/身份 | 状态 |
| --- | --- | --- |
| Sub2API | `0.2.24-52t.1`，revision `731bc2546c4d272ff03bbd63aecc2c13d44a0f03` | healthy，restart0，health200 |
| 工作台 | `v0.16.0-52t.1`，revision `e1a9fac6407d0894c0b5dc60fc6e4d0fefc2eee7` | running，restart0，无healthcheck |
| 积分 | `0.1.169-b64a0110ab2c` | healthy，既有restart1 |

PostgreSQL17.8-alpine和Redis8-alpine健康。磁盘34G/已用约20G/可用13G。未创建、替换或重启上述容器。

- 生产账户33的 `images_url_to_b64_json` 仍未设置，启用待实施；须用既有管理员配置仅开启此账户字段，确认缓存更新，不能覆盖整段extra。
- 当时只读快照显示 `video_proxy=edge`、TTL3600；本条是生产配置历史观察值，不代表当前候选继续生成/依赖私有签名代理。本任务不修改生产配置，实际启用状态须按独立只读盘点确认。
- image Nginx API缓冲关闭、send/read timeout3600秒。配置及所查环境未覆盖响应读取大小上限，当前代码默认128MiB；不为此修复放大全站缓冲。
- 官方247–252相关迁移已存在；本次图片修复没有新迁移。

## 被取代的旧交付计划（仅审计）

1. 本地工作台无收费模拟已完成；真实上游与生产浏览器验收待切换后执行，新增收费生图需另行明确授权。
2. 旧计划曾考虑将图片恢复补丁带入候选；该私有 delivery 补丁不进入当前候选，按 v0.2.28 官方同步 API 适配工作台。
3. 旧计划中的私有补丁镜像交付/部署安排已被取代；当前 Sub2API 候选按官方媒体实现单独验收，工作台兼容变更独立交付且不得依赖对象存储。
4. 账户 `images_url_to_b64_json` 回填开关、video proxy 设置和旧 Worker 状态不作为本轮工作台同步接口的前置条件；任何后续调整须单独经用户确认。

直链仍受上游CORS/到期影响，Base64优先/官方回填用于减少依赖。旧过期代理链接不会自动恢复；下载重试不得隐式创建收费任务。
