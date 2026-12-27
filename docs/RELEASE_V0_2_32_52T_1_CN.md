# v0.2.32-52t.1 发布交接（执行中）

> 截至 2026-12-27：私有 Tag、Release 与 GHCR 镜像已完成；服务器缓存与生产切换仍未执行。

## 固定身份

| 项目 | 值/状态 |
| --- | --- |
| 官方版本 | `v0.2.32` |
| 官方 peeled commit | `998890b2d8841464191cea06a297b27d39adb2f6` |
| 私有升级起点 | `c71d52df17f8adf5e81df8c4c833a502f118d775` |
| merge-base | 官方 `v0.2.29`，`b0d97176144fddc6e860a011bb43e10397650165` |
| 候选分支 | `codex/upgrade-v0.2.32-52t` |
| 候选版本/tag | `0.2.32-52t.1` / `v0.2.32-52t.1`（已创建） |
| 迁移 | 新增 `253_group_image_price_8k.sql`，需隔离 PostgreSQL 验证 |
| 发布策略 | `image-update-required` |
| PR / CI / 安全 / Release / digest | PR #26 已合入；Release run 52088786477 成功；GHCR manifest `sha256:2cf908526b3bba418a60114fffa07effecc3766c8ec060118fa5e3c85adc3404`；双架构/附件已发布 |
| 服务器缓存 / 生产切换 | 待单独只读缓存；用户手工切换 |

## 源码与行为边界

- 官方网关、协议、计费、缓存、故障切换、重试、模型目录和账号调度以 v0.2.32 为准。
- 保留积分/签到桥接、TTFT、Codex 48 KiB 头保护、KeyingPay V2、现有首页/帮助契约和既有部署边界。
- 提链/额度卡保持已退役状态；历史迁移只读审计，运行时代码、入口和部署不恢复。
- 图片/视频遵循 Sub2API 官方代码；独立 `infinite-canvas`、积分服务及其他容器均不在本次发布范围。
- 私有在线更新器不能安装本私有版本：当前更新源为官方 `Wei-Shaw/sub2api`。本版本含迁移、Ent/前端变化，必须使用镜像/Compose 路径。
- 首次 PR 安全扫描指出 axios/es-toolkit 两项 high advisory；候选依赖已升级/覆盖到 axios 1.22.0 与 es-toolkit 1.53.1，本地 audit exception checker 通过，需以更新提交的 GitHub security checks 作为最终证据。

## 记录模板（完成后更新）

```text
最终 PR merge commit：`adbfa80e18443370a207323665817d40b1e86118`
精确 annotated Tag object / peeled commit：Tag `v0.2.32-52t.1` 已推送；peeled commit `adbfa80e18443370a207323665817d40b1e86118`
后端/前端/积分/隔离 PostgreSQL/安全门禁：Release run `52088786477` 全部成功
GitHub Actions run：`52088786477`（attempt 2）
GoReleaser 版本与 SIMPLE_RELEASE：完整 Release workflow，`SIMPLE_RELEASE=false`
Release checksums 与附件回读：Release 已发布 checksums 与五平台归档
GHCR index digest / amd64 digest / arm64 digest：GHCR package digest `sha256:2cf908526b3bba418a60114fffa07effecc3766c8ec060118fa5e3c85adc3404`；平台 manifest 由 Release workflow 生成并校验
OCI revision 与私有 Tag peeled commit 一致性：Release 校验通过
服务器仅缓存镜像的时间和只读证据：pending
生产容器是否变化：未变化（本任务未执行服务器切换）
维护者手工切换和回滚点：pending
```

## 手工切换提示

镜像发布/缓存不等于上线。用户确认切换窗口和数据库备份后，按服务器当前 Compose 服务名手工更新**仅 Sub2API**；本交接不执行 Compose，不触碰积分、工作台、额度卡历史服务、Nginx/Redis/数据库，也不自动执行任何资金清算或余额修复。
