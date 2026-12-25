# 灵枢 · Lingshu 现状与计划

一页看懂项目：怎么搭的（第 1–4 节）、现在做到哪（第 5 节）、接下来做什么（第 6 节）。
“做什么、为什么”以 `docs/decisions.md` 为准，两者冲突时先改 `decisions.md`。完成的工作在第 5 节只留一句话，验收细节和发布证据追加到 `docs/history.md`，这份文件不再写流水账。

---

## 1. 整体结构

一个 Go 二进制 `lingshu`，一个进程，三类路由（另有 `/v1/usage` 供工具用 API key 查余额）：

| 路径 | 用途 | 鉴权 |
|---|---|---|
| `/v1/chat/completions`、`/v1/messages`、`/v1/responses`、`/v1/systemone` | 网关透传 | API key（`Authorization: Bearer` 或 `x-api-key`） |
| `/api/...` | 管理端和用户端的 JSON 接口 | 登录会话（cookie） |
| `/` 其余路径 | 前端页面（构建产物嵌入二进制） | 前端自己判断登录状态 |

技术选择：
- Go 标准库 `net/http` 做路由；`pgx` 连 PostgreSQL；`shopspring/decimal` 算钱；`bcrypt` 存密码。依赖越少越好。
- 数据库迁移：SQL 文件嵌入二进制，启动时按顺序执行。
- 前端：React + TypeScript + Vite + Ant Design（管理后台以表格、表单为主，Ant Design 现成组件最全）。
- 本地开发库：单独起一个 `lingshu-postgres` 容器（端口 55432），不碰本机已有的 lobe 数据库。镜像 `postgres:17-alpine`。

## 2. 代码目录

```text
lingshu/
├── cmd/lingshu/            # main：启动服务、建管理员等子命令
├── internal/
│   ├── config/             # 读环境变量
│   ├── store/              # 数据库访问 + migrations/*.sql
│   ├── relay/              # 四个协议的透传及 Messages / Responses 双向转接
│   │   ├── bridge/         # Responses → Messages 转换和事件状态机
│   │   ├── messagesbridge/ # Messages → Responses 转换与事件状态机
│   │   └── usage/          # 各协议 usage 解析和统一口径
│   ├── router/             # 选渠道、重试、渠道冷却
│   ├── probe/              # 模型检测：检测题和官方样本（data/，编译进程序）、出题、评判
│   ├── billing/            # 算钱、结算、准入检查
│   ├── payments/           # 五种支付适配、报价、官方验签和查单
│   ├── auth/               # 登录会话、API key 校验
│   └── api/                # /api 下的管理端、用户端接口
├── web/                    # React 前端
├── scripts/                # 冒烟测试等脚本（读 .env）
│   └── probe/              # 模型检测本机脚本 probe.py、鹈鹕腿部测量 legs.js（检测题和官方样本在 internal/probe/data/）
├── deploy/                 # DMIT 的 systemd、Caddy、PostgreSQL 容器和备份配置
└── docs/
```

## 3. 数据表

金额统一 `NUMERIC(20,10)`，单位 USD。价格单位是"每百万 token 的 USD"。下表只列核心表和关键字段，完整结构以 `internal/store/migrations/` 为准。

| 表 | 关键字段 | 说明 |
|---|---|---|
| `users` | username、password_hash、role（super_admin / admin / user）、balance、reserved（预扣冻结）、enabled、note、preferences | 余额允许为负（小额透支）；角色只控制后台权限 |
| `groups` | name、ratio、enabled、is_public、retry_count、is_collection | 服务分组，决定倍率、渠道归属、可用范围和失败重试次数；集合不挂渠道，按模型走成员分组 |
| `collection_groups` | collection_id、group_id | 集合包含哪些普通分组 |
| `user_groups` | name、is_default | 用户分组，例如 default、internal |
| `user_group_members` | user_id、user_group_id | 用户所属的用户分组 |
| `group_user_groups` | group_id、user_group_id | 限定范围的服务分组允许使用的用户分组 |
| `models` | name（站内标准名，唯一）、input / output / cache_read / cache_write 价格、price_rules、fast_multiplier | 存在定价记录即可供已启用渠道映射调用，零价有效 |
| `channels` | name、template、api_key、priority、enabled、base_url_chat / base_url_messages / base_url_responses / base_url_systemone | 地址表示上游原生能力；Messages 与 Responses 地址互相提供转接 |
| `channel_groups` | channel_id、group_id | 渠道属于哪些服务分组 |
| `channel_models` | channel_id、model_id、upstream_name | 名称映射；upstream_name 为空表示和标准名相同 |
| `api_keys` | user_id、name、key_hash、key_prefix、group_id、quota_limit、quota_used、enabled、expires_at、last_used_at | 只存哈希，完整 key 创建时只显示一次 |
| `request_logs` | 见下 | 一个客户端请求一行 |
| `projects` / `project_members` / `project_groups` | 池子余额与冻结、邀请码；成员、审批状态和每人额度上限（按天 / 周 / 月）；开放分组 | 项目额度：项目 key（`api_keys.project_id`）从项目池扣，日志记 `project_id` |
| `request_captures` / `conversation_blobs` | 骨架、回复 / 去重的内容块 | 对话留存：每次调用一条骨架，消息和 system、tools 按 SHA-256 去重存块（gzip） |
| `balance_adjustments` | user_id、amount、balance_after、operator_id、note、topup_order_id | 管理员调整及自动充值流水，订单关联唯一 |
| `payment_config_versions` / `payment_services` | provider、config、secrets / enabled、version_id | 不可变商户配置版本与当前服务开关 |
| `topup_orders` | user_id、provider、version_id、environment、credit_usd、amount、currency、unit_price、status | 报价、支付会话及到账状态 |
| `sessions` | token_hash、user_id、expires_at | 登录会话，只存 token 的 SHA-256 |
| `registration_codes` / `redeem_codes` | code_hash、使用 / 撤销时间 | 注册码、兑换码，明文只在生成时显示 |
| `operation_logs` | 操作人、受影响用户、动作、对象快照、改前 / 改后 | 操作日志，与业务改动同事务写入 |
| `probe_runs` | channel_id、model、baseline、preset、status、report | 模型检测记录 |
| `settings` | key、value | 汇率及模式、充值开关、注册方式、API Base URL、部署模式、预扣与限流参数等 |

`request_logs` 字段：request_id、user_id、api_key_id、group_id、protocol、upstream_protocol、operation、conversion_diagnostics、model、upstream_model、channel_id、stream、status（success / client_cancelled / upstream_error / rejected）、http_status、error、input / cache_read / cache_write / output / reasoning tokens、usage_estimated、价格与倍率快照、cost、attempts、首字节与首内容耗时、缓存状态、取消阶段、尝试轨迹、总耗时、读体与发往上游时刻、upstream_response_id、client_ip、reasoning_effort、service_tier、failed_channel_ids、channel_key_id、failed_key_ids、upstream_header_ms（上游响应头到达时刻）、group_name 快照（集合记“集合 › 成员”）、created_at。

## 4. 关键实现规则

### 透传与转接
- Responses 与 Messages 可以双向直接转换；两方向映射规则分别见 `decisions.md` 对应小节；压缩和 WebSocket 能力以 Responses 入口为准。下列原样保留规则用于原生透传。
- 请求体只改三处：`model` 换成渠道的上游名；chat 流式请求加 `stream_options.include_usage: true`；模型没开放 Fast 时去掉 `service_tier`。都是计费正确的前提，所以不做“请求透传”开关。其余字段原样保留，包括网关不认识的字段（用原始 JSON 改写，不先反序列化成结构体）。
- 请求头：换掉鉴权头，`User-Agent`、`anthropic-version`、`anthropic-beta` 等原样转发。
- 流式：收到上游一个事件就立刻转发并 flush，不攒包。
- 客户端没要 `include_usage`、是网关加上的：转发时去掉"`choices` 为空且只带 usage"的那一块。
- 出错时按入口协议的格式返回错误（OpenAI 格式或 Anthropic 格式），用户的 SDK 才能正常解析。

### usage 统一口径
| 入口协议 | 输入（不含缓存） | 缓存读 | 缓存写 | 输出 |
|---|---|---|---|---|
| chat | `prompt_tokens` − 缓存读 − 缓存写 | `prompt_tokens_details.cached_tokens` | `prompt_tokens_details.cache_write_tokens`（Moonshot） | `completion_tokens` |
| messages | `input_tokens` | `cache_read_input_tokens` | `cache_creation_input_tokens` | `output_tokens` |
| responses | `input_tokens` − `cached_tokens` | `input_tokens_details.cached_tokens` | — | `output_tokens` |
| systemone | `input_tokens` | — | — | `output_tokens` |

- 流里每个字段取最后出现的值，不累加。
- 输入和缓存都没实报时按请求体估算输入，输出没实报时按已收到的生成内容估算，补估时记 `usage_estimated = true`。估算规则：中日韩文字每字 1 token，其他字符每 4 字节 1 token（各家分词器都不是 tiktoken，引入它不会更准）。

### 计费
- 准入：可用余额（余额 − 冻结）够预扣、key 启用、key 未超限额、用户仍有权使用 key 所在分组、未超并发和频率限制，否则直接拒绝并提示原因（规则见 `decisions.md`「预扣费与调用限制」）。余额或额度不足返回 402（不用 429，否则 Claude Code 等客户端会反复重试）。
- 结算：cost = Σ(各项 token × 单价 / 1e6) × 分组倍率。一个请求只结算一次，在一个数据库事务里同时扣用户余额、加 key 的已用额度、写日志。
- 按 `decisions.md` 的流式规则：用户断开按已生成部分扣；上游出错或截断不扣；失败的尝试不扣。

### 路由
- 候选渠道 = 属于 key 所选分组（集合按模型取第一个提供它的成员分组）∩ 有可服务入口的地址（Messages / Responses 互相转接，各受调用设置里的开关控制）∩ 有这个模型 ∩ 启用；冷却中的渠道排在后面。
- 先用最高优先级一档，档内按会话固定渠道（渠道亲和）；失败后先试同档其他渠道，再往下一档。渠道级失败重试次数按服务分组设置（0–4，默认 2），换 key 不占次数；总时限 2 分钟。
- 仅在响应头、响应体和 Flush 均未发出时可重试，等待重试期间取消零扣费。
- 审核拒绝和参数错误直接返回，桥接客户端类型不兼容跳过渠道，两者均不计失败。鉴权、欠费和限流换 key，渠道故障与引用下载超时换渠道，详见 [路由与重试](decisions.md#路由与重试2026-10-18)。
- 同一渠道连续失败 3 次 → 冷却 5 分钟。冷却中的渠道排到最后而不是剔除：全部渠道都在冷却时仍然要试。
- 等上游响应头的时限：流式 45 秒（2026-12-17 按实测长尾上调）、非流式 5 分钟，超时换渠道。
- 流式请求先读到上游第一个事件再给客户端回响应头：第一个事件就是错误时还能换渠道。
- 上游错误响应里如果出现渠道 key，替换成 `***` 再返回给用户和写日志。
- 带 `previous_response_id` 的请求严格绑定原渠道和原 key，只有 WebSocket 连接内的预热记录免查库。

## 5. 当前状态（2026-12-26）

网关稳定性第 ⑥ 步已在本地接入上传卡死恢复、慢上传保护和地区拒绝后的空闲连接清理，迟到的成功不会覆盖新冷却，失效密钥到期由单个请求复查（见 [验收记录](history.md)）。

2026-12-21 核实时，主线最新提交 `6ff101b`（PR #158，许可证切换为 MITNC-1.0）；DMIT 商业版（`https://gateway.piqode.com`）与 UM580D 课题组团队版问渠（`https://wenqu.focuskeeper.cn`）两套线上实例均运行同一官方二进制 `d110b3b`（PR #156，2026-12-21 核实）。近期上线：自动映射支持 `preview`/日期/推理档位后缀（#149）、渠道质量报告 v3.4 十一项平铺与容差状态（#150、#151）、流式收头超时上调至 45 秒（#155）、部署环境变量品牌与外挂独立静态门面（#156，见 [站点门面规范](storefront.md)）及问渠公网域名切换（#157）。

| 模块 | 现在有什么 |
|---|---|
| 网关 | chat / messages / responses / systemone 四个入口透传，Messages / Responses 双向转接（应急开关在系统设置「调用设置」）；优先级分档、渠道亲和、按分组次数换渠道重试、冷却；预扣费、按用户的并发和频率限制；GPT Fast 档位计费 |
| 计费 | 模型四项单价 + 价格规则（长上下文、日期、时段、周末）× 分组倍率（集合按实际成员的倍率）；汇率手动或实时（Frankfurter） |
| 渠道 | 标准模板与各厂商官方模板（含 OpenRouter、Gemini、Anthropic、TypeSafe / Nace、OpenCode Zen、NVIDIA）、渠道代理、按需余额查询、24 小时连接状态、冒烟测试；一个渠道多把 key（上限 50，会话固定、限流 / 失效自动换 key）、渠道备注；模型映射识别厂商前缀、版本号分隔符及 preview / 日期 / 推理档位后缀 |
| 用户 | 超级管理员 / 管理员 / 成员；用户分组控制服务分组可见范围；注册码注册；API key 可选过期时间与点击行编辑、用户编辑右侧抽屉；登录防护（频率限制 + 工作量证明）；项目额度（创建人转入的共享额度池、邀请码加审批、成员周期额度上限与转让、开放分组，组件默认关） |
| 钱包 | 五家支付适配（EPay 已真实开放）、兑换码独立开关（同步钱包入口与兑换接口）、用 API key 查余额（`/v1/usage`） |
| 日志 | 调用日志（耗时拆分、IP、推理强度、换渠道失败记录）+ 操作日志（同事务写入、改前改后对比）；对话留存（组件默认关，按会话去重存请求和客户端实际收到的回复，管理员在请求详情查看和下载） |
| 模型检测 | 渠道质量（v3.4 十一项平铺、四项容差状态、缓存命中率）与模型指纹（105 道 GPT 题池含 6.2-sol / 6.2-astra 双轮样本、65 道 Claude 题池）独立执行，规则见 [模型检测](decisions.md#模型检测) |
| 运维 | CI + DMIT 合并即自动发布（破坏性迁移暂停待确认）、发布前备份 + 每日分层备份、`main` 分支保护；UM580D（问渠）使用同一二进制手动同步，外挂静态门面与部署环境变量品牌，详见 [部署与运维](deploy.md) |

## 6. 下一步

不再区分使用模式，功能都是可开关的组件（2026-11-11，见 `decisions.md`「核心加组件，不分模式」）。候选方向，顺序和范围待和用户对齐后写进 `decisions.md`：

- **长程稳定性、计费纠偏与可观测升级（2026-12-21 完成调研与盲审，待拍板排期）**
  - 已对照 `references/magpie` 源码、DMIT / 问渠线上只读日志并完成独立架构盲审，沉淀在 [长程稳定性与可观测研究](research/magpie-stability-and-observability.md)。
  - 建议按四步小步落地：① 紧急止血（两处已复现 panic、等待重试取消误扣、内容审核 403 误停 Key、上传中断与 413 拆分、强绑定查库吞错、个人日志渠道名脱敏）；② 协议终态与 200 假成功校验 + 取消缓存计价修正 + 保留 45 秒收头并补全流式无进展与写超时；③ 非破坏性迁移补受控尝试轨迹、可信缓存命中率/覆盖率、对话留存页签懒加载与按需提示词拆解；④ 基于新数据再决定热缓存亲和与更细冷却/慢路策略。
  - 仅收 HTTP 200 响应头、无内容和用量即取消时暂估输入并标记 `header_only`，待核对真实账单。
- **模型检测完善**
  - 鹈鹕只作参考、不进页面检测（xhigh 单次也只有约三分之一真实蹬踏，见 `research/model-probe.md`）。
  - GPT-6.2 官方样本已入库（6.2-sol 与 6.2-astra 各两轮，题池 105 道；旧 6.1-sol、6-astra 样本保留用于识别冒充）。后续关注 GPT-6.3-astra 官方对照与原生音频快筛可行性评估。
  - 第三方检测站（hvoy、ztest、cctest）的抓包在 `references/probe-sites/`，结论见 `research/model-probe.md`。借鉴项还剩：Claude 服务端工具（web_search、code_execution）和图片输入。数字序列指纹已评估，分不清具体型号，不接入（见 `research/model-probe.md`）。
  - 知识时效题库：提示词要求直接回答、禁止联网搜索、禁止参考对话；用官方账号采集四个型号的样本。
  - 官方 API 环境（无 Codex 注入提示词）的样本：luna 在 API 环境下距离 0.44，贴近阈值。
  - 扩大同条件官方难递推题库（sol 已有 20+5、astra 20、terra 5；Claude 尚缺），补采默认推理、性能、输出计量的同条件基线；答错只作为观测，不设降级硬门槛。
  - GPT 渠道现状（2026-11-19 实测，见 `research/model-probe.md`「三家 GPT 渠道实测」）：pikaqiu 最像原生纯池；aresai 背后是真 sol、能力没测出损失，但中间有自己的处理层（缓存数自算、拦测活句）；超超有固定约 4150 token 注入、间歇零推理作答。路由怎么调由用户定。新增候选项“Juice”：官方 Codex 一律拒答，回答了就说明不是官方环境（咔咔 3/3 回答 48），见 `research/model-probe.md`。
  - Claude 官方样本两轮（OpenRouter 锁定 Anthropic 一轮、kirisame 一轮，交叉验证见 `research/claude-probe.md` 第九节），题池 65 道；Sonnet 单独检测、知识时效题未做。
- **对话留存**：第一版已做（系统设置「调用设置」开关，默认关；管理员在全站日志请求详情里看和下载）。后续：按会话浏览、成员看自己的、批量导出、保留期限与清理、密钥打码、告知用户。
- **项目额度**：已做（规则见 `decisions.md`「项目额度」），组件默认关闭，在「系统设置 → 主设置 → 项目」开启，「用户」里逐个打开“允许创建项目”；成员侧边栏「我的项目」。后续候选：余额不足提醒、按项目看调用日志。研究见 `research/team-gateway.md`。
- **自有号池**：现用 sub2api 反代质量不够；作为灵枢的兄弟项目单独做，不急，灵枢只把它当渠道接。
- **Claude 渠道**：Relay-claude 分组现役 kirisame（渠道 23）和大王 claude（渠道 62，2026-11-17 换分组后复测为满血 Opus、计费正常，实扣约官方价 0.72 倍，约 1% 请求 524，见 `research/claude-probe.md` 第十节）；Anthropic Platform 余额不足。kirisame 只放行 Claude Code 客户端（2026-11-17 实测，校验规则见同文件第九节），检测流量已能通过，转接请求不伪装客户端。Codex → Claude 转接 2026-11-19 在大王上验收通过（#116，见 `history.md`）。同日大王号池耗尽（503 All available accounts exhausted），用户先切到 Kiro 号池（实测每请求多约 5000 token 计费输入、带零宽字符水印），随后改为大王的高价 Claude 线路，只作兜底（优先级 0，低于 kirisame）；上面 11-17 的复测结论是切换前的，高价线路还没复测。
- **运维缺口**：异地备份、告警通知（见 `decisions.md`「待定」）。
