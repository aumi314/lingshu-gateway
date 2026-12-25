# 历史记录

已完成工作的验收记录、发布证据和被取代的旧决策，原文搬运，供追溯。日常开发不需要读；现状看 `docs/plan.md`，现行决策看 `docs/decisions.md`，运维看 `docs/deploy.md`。

---

## 一、开发与验收记录（原 `docs/plan.md`）

### 2026-12-03 · 渠道质量报告四项状态（本地）

- 智商按标准答案及错题数展示状态。注入沿用超出基线 1000 token 的告警线，首字和输出速度按同条件基线容差展示。前端构建、前端单元测试和模型检测浏览器回归通过，覆盖容差边界、缺基线、缺测及部分数据已足以判异常的报告。

### 2026-12-03 · 渠道质量报告平铺（本地）

- v3.3 原先按链路、模型本身、输出与计量三层展示，顶部汇总异常和缺测，附原始证据。v3.4 改为标题、检测信息和十一项。存量 v3.3 继续使用保存时的判定。
- 新检测将同题短基准的多组特征判为混池异常，记录协议流、正文拼接及输入、输出、缓存核对结果。保留历史质量与指纹报告的原展示。
- 临时 PostgreSQL 上的 Go 全量测试、`go vet ./...`、前端构建、前端单元测试和 `web/tests/probes.browser.cjs` 均通过。浏览器覆盖 v3.3 存量、v3.4 完成与中止、旧版及指纹报告。未调用真实上游，未部署。

### 2026-11-30 · 参考采样与入库
- Magpie 官方 Codex astra 实测 17 道递推、6 道性能题全部 HTTP 200 正常结束；合并历史样本去重后，astra 20 道递推全部正确，三道短题输入均为 9997 token。新增可续跑采集 CLI 与校验导入脚本，报告附同条件实测参考，输出缺报与明确报零分离。
- 本机模型列表未暴露 sol；保留历史 20+5 题。kirisame 渠道 23 最后两次业务请求异常，实时凭据调用未完成，按用户决定跳过新采样，不伪造 Claude 基线。
- 费用仍为站内基础价估算；发布前须通过 CI，确认线上无运行中的检测，由既有自动发布流程备份并更新。

### 2026-11-30 · 十一项检测整合（本地，未部署）
- 在 feat/probe-eleven-complete 独立工作树从 #144 继续，保留旧报告结构和指纹检测。加入真实历史官方 Codex 难递推样本、自适应 5+15、长文单次、推理开关、长输出计时、独立计量、缓存新会话对照和十一项界面。
- 官方基线来自 WSL 历史校准结果 `_scratch/exp/official-rec20.json` 与 `_scratch/calib/a-*.json`；入库记录 manifest/result SHA-256，未生成或伪造官方作答。现有基线覆盖有限，缺条件只展示观测。
- 未发起付费实测，未发布生产。验收与剩余工作见当前计划。

### 原文件头的状态摘要

状态：**已确认**（2026-10-18），当前进度见第 7 节。现役部署为 DMIT 洛杉矶服务器，入口 `https://gateway.piqode.com`；源码与构建在本机 WSL。标准渠道模板已发布 DMIT，详见 `docs/deploy.md`。模型可用性按“定价记录存在即配置完成”处理；schema 12、TypeSafe / Nace 仅显示 System One 协议地址及简化说明，以及新建渠道默认标准预设均已发布 DMIT。
多支付应用已发布 DMIT；EPay 已通过真实付款并开放。注册管理已发布 DMIT，线上数据库为 schema 14；注册默认仍关闭。实例级 API 接入地址设置已发布 DMIT。
模型图标（2026-10-24 ✅ 已发布 DMIT）：管理员定价和用户模型页复用厂商图标，按模型名称识别，已补齐 Grok 和 Muse；按 DMIT 现有 27 个模型检查，两张表均显示 27 个厂商图标。前端类型检查、构建及本地浏览器排版检查已通过。DMIT 程序哈希、健康检查和公网页面资源均已核对，发布凭证见 `docs/deploy.md`。
2026-10-25 项目资料整理：维护环境统一为本机 WSL 与 DMIT，部署说明集中到 `docs/deploy.md`，删除过期部署文件并更新引用。本次仅整理维护资料、注释和模板说明，无数据库或计费行为变更。
依据：`docs/decisions.md`（已定决策）、`docs/research/upstream-protocols.md`（上游实测）。

部署使用模式（2026-10-26 ✅ 已发布）：系统设置显示自用、公司团队网关、商业中转；现阶段仅公司团队网关可选。设置持久化到现有 settings 表，并由管理接口校验。默认公司团队网关，无数据库迁移。前后端构建、发布程序哈希、公网健康页和新前端资源核对通过；DMIT 发布证据见 `docs/deploy.md`。
管理列表 ID（2026-10-26 ✅ 已发布）：用户和服务分组列表已增加与渠道页一致的 ID 列，三处表头统一为 `ID`，显示真实记录 ID。类型检查、前端及程序构建通过；DMIT 登录后页面、显示值与接口 ID 一致性、运行程序及公网资源哈希已核对。仅前端展示，无接口或数据库变更；发布凭证见 `docs/deploy.md`。

### 5. 分阶段

每个阶段结束都能实际跑起来验证，验证通过才进入下一阶段。

#### 阶段 0：骨架
做：Go 模块、目录结构、配置读取、数据库迁移、`lingshu admin create` 子命令、`/healthz`；本地 Postgres 容器；`make dev / test / build`。
验证：`make test` 通过；服务启动后 `/healthz` 返回 200；数据库表全部建好。

#### 阶段 1：透传跑通
做：三个入口的透传（单渠道，不重试）；API key 鉴权；usage 解析；写请求日志。渠道和模型先用 SQL 种子数据配置（管理界面在阶段 4）。
验证：
- 单元测试：用实测抓到的真实 SSE 数据做测试样本，覆盖 7 个模型的 usage 解析。
- 冒烟脚本 `scripts/smoke`：7 个模型，流式 / 非流式各调一次，日志里的 usage 和直连上游拿到的一致。
- Claude Code 用灵枢地址 + key 调 `qwen3.8-max`，能正常对话、能用工具。

#### 阶段 2：计费
做：价格、分组倍率、结算、准入、key 限额、断开 / 上游出错规则、usage 估算兜底。
验证：
- 单元测试：算钱（含缓存）、余额透支、限额拒绝。
- 用模拟上游（`httptest`）测：中途断开、中途出错、没有 usage 三种情况下的扣费是否符合规则。
- 抽查日志：usage × 单价 × 倍率 = 实际扣费。

#### 阶段 3：路由与重试
做：多渠道、优先级分档、档内随机、错误分类重试、渠道冷却、`previous_response_id` 粘渠道。
验证：模拟上游测 429 / 500 / 400 / 首字节后断流 / 冷却恢复；真实环境里故意把主渠道 key 填错，请求自动切到兜底渠道。

#### 阶段 4：前端
做：
- 管理端：用户（建、角色、改余额、用户分组成员）、用户分组管理、服务分组（倍率、启停、可用用户范围）、模型和价格、渠道（模板、拉取模型、名称映射、冒烟测试）、全站日志。
- 用户端：登录、余额、可用分组及模型和价格、key 管理、自己的日志（按时间、模型筛选，显示汇总金额）。

内置渠道模板列出各上游的默认地址、协议和模型列表；没有 `/models` 的上游可以由模板预置模型，或由管理员手动输入。
验证：在浏览器里走完整流程：建用户 → 设余额 → 用模板建渠道 → 映射模型 → 冒烟测试 → 用户登录 → 建 key → 调用 → 看到日志和扣费。

#### 阶段 5：部署与验收
做：本机 WSL 编译后上传 DMIT；PostgreSQL 容器；systemd 服务；Caddy HTTPS 入口。安装、发布、备份和恢复按 `docs/deploy.md` 执行。
验证：HTTPS 正常；流式输出不攒包；核对协议、用量、计费和备份恢复，验收记录见第 7 节。

### 6. 项目代码约定（确认后写进 AGENTS.md）

- 目录按第 2 节，新增顶层目录要先更新本文件。
- 金额只用 decimal，禁止 float。
- 密钥只放 `.env` 或数据库，不进 git、不进日志、不打印。日志里的 key 只显示前缀。
- 改协议处理或计费逻辑，必须带测试；测试样本优先用真实抓到的上游数据。
- 每个阶段完成后，更新 `decisions.md`（如有新决策）和本文件的进度。

### 7. 进度

| 阶段 | 状态 |
|---|---|
| 0 骨架 | ✅ 完成（2026-10-18） |
| 1 透传 | ✅ 完成（2026-10-18） |
| 2 计费 | ✅ 完成（2026-10-18） |
| 3 路由与重试 | ✅ 完成（2026-10-18） |
| 4 前端 | ✅ 完成（2026-10-18） |
| 5 部署与验收 | ✅ DMIT 验收完成（2026-10-23） |

#### 阶段 1 验收记录（2026-10-18）

- 单元测试：14 个真实上游样本的 usage 解析；9 个网关测试（模拟上游）覆盖模型名改写、未知字段保留、`include_usage` 代加与剥离、`?beta=true` 转发、换入口提示、上游错误原样返回、截断识别、客户端断开取消上游、`/v1/models`。
- 冒烟测试 `scripts/smoke.py`：7 个模型 × 流式/非流式，21 项全部通过，日志 usage 与客户端收到的一致。
- Claude Code（干净配置）经灵枢调 `qwen3.8-max`：工具调用正常；提示缓存生效（第 1 次写入 15825 token，第 2 次全部命中）。
- 实测发现并修复：Claude Code 可能同时带 `x-api-key` 和 `Authorization` 两个不同的 key，网关改为逐个尝试。
- 已知：Claude Code 不认识非 Claude 的模型名，会提示按 200k 上下文处理，可以用它文档里的环境变量设置上下文窗口；Codex 也会对非官方模型名采用默认参数。以后写接入说明时要提到。

#### 阶段 2 验收记录（2026-10-18）

- 单元测试：算钱（含缓存读写、分组倍率、极小金额不丢精度）、准入（余额为 0 / 为负、key 额度用完）、估算量级。
- 网关测试（模拟上游）：成功扣余额并累加 key 额度；倍率生效；余额不足 / 额度用完 / 无分组权限被拒且不请求上游；透支一次后下一次被拒；上游 429、流截断、流里报错都不扣费；用户断开按估算扣费；上游没给 usage 时按估算扣费。
- 真实冒烟：21 项全部通过，每笔扣费 = 用量 × 价格快照 × 倍率，余额减少总额与日志扣费合计精确一致。
- 真实断开测试（Qwen、GLM）：记为 client_cancelled，按估算扣费。
- 已知局限：用户中途断开时，输入按请求内容估算，不含上游自己加的隐藏提示词，会偏低（实测 Qwen 估 14，完整请求上游报 68）。金额很小，先接受。

#### 阶段 3 验收记录（2026-10-18）

- 单元测试：错误分类、冷却（连续 3 次、401 立刻、成功清零、到期恢复）、冷却渠道排到最后。
- 网关测试（模拟上游）：5xx 换到兜底渠道且兜底收到自己的上游模型名、只扣一次费；400 不重试；401 渠道只被请求 1 次就冷却；连续 3 次 503 后冷却；全部失败返回最后一个错误、日志记下每个渠道的原因、不扣费；第一个事件就是错误的流换渠道；发出内容后断流不重试；响应头超时换渠道；同优先级随机分流；`previous_response_id` 发回原渠道，原渠道停用时提示开新对话；上游回显的 key 被遮掉。
- 真实环境：加一个 key 填错、优先级更高的 DeepSeek 渠道，第 1 次请求 401 后自动切到正常渠道（attempts=2），后两次直接走正常渠道；用户三次都是 200。
- 重构后真实冒烟 21 项全部通过，余额与扣费一致。
- 顺带修复：阶段 1 的请求改写会修改原始请求，重试时会漏掉 usage 块的剥离，改为每次尝试从原始请求重新生成。

#### 阶段 4 验收记录（2026-10-18）

- 后端 `/api`：登录会话（cookie，30 天，HttpOnly + SameSite=Lax，HTTPS 下自动加 Secure）、偏好、改密码、key 管理、模型价格、日志与汇总；管理端用户 / 余额（加减或直接设为，记流水）/ 授权分组 / 分组 / 模型 / 渠道（模板、拉取模型、名称映射、冒烟测试）/ 全站日志 / 汇率。9 个接口测试：登录与会话失效、偏好校验、改密码后其他设备下线、key 只显示一次与分组权限、普通用户访问管理接口 403、余额调整与流水、渠道 key 不出服务器、用户日志不含渠道信息、静态页面与缓存头。
- 前端：React + TypeScript + Vite + Ant Design 6，构建产物嵌入 Go 二进制（约 13MB）。用户端：概览（余额、今日 / 本月花费、接入地址）、API keys、模型与价格、账户日志（原“使用记录”）、设置（语言 中文/English、货币 美元/人民币、主题 跟随系统/浅色/深色，存在账号上）。管理端：用户、分组、模型、渠道、全站日志、系统设置。
- 无头浏览器验收：11 个页面无前端报错或废弃警告；端到端走完"建用户 → 设余额 $5 → 添加站内模型 → 自定义模板建渠道 → 拉取模型并映射 → 冒烟测试通过 → 新用户登录建 key → 用 key 调网关 → 日志可见、余额正确扣成 $4.9940"；切换英文 + 人民币 + 深色正常。
- 端到端使用本地模拟上游；真实上游的转发与计费已在阶段 1–3 验证。
- 已知：服务端返回的错误提示只有中文，英文界面下错误信息仍是中文。

#### 阶段 5 DMIT 验收记录（2026-10-23）

- DMIT 洛杉矶部署：`lingshu.service`、`lingshu-db.service`、PostgreSQL 容器及备份 timer；Caddy 提供 `https://gateway.piqode.com`。公网 HTTPS、管理员登录、Secure / HttpOnly 会话 cookie、首页和构建资源验证通过。
- 9 个启用渠道、12 个模型映射，三种聊天协议共 **36/36** 个真实流式测试通过，均上报完整用量。
- 公网正式调用：Chat 流式、Messages 与 Responses 非流式均 HTTP 200。Chat 收到 259 个 SSE 事件和 `[DONE]`，首事件 0.415 秒，事件最大间隔 0.371 秒，作为本轮样本记录。
- 三笔日志按 token × 价格 × 分组倍率核对，总扣费 `0.0003729000 USD`，与测试账号余额减少、key 已用额度精确一致。测试用户与 key 已停用，会话已撤销，日志保留。
- 日常备份完成恢复演练，当时 schema 9 的 15 张表逐表行数一致。当前版本、schema、后续发布和备份记录统一见 [现役部署](deploy.md)。

### MVP 之后（2026-10-19 → 10-21）

团队正式使用前的加固和运营工具。决策细节见 `docs/decisions.md` 对应小节。

DeepSeek 峰谷配置复核（2026-10-23 ✅ DMIT 修正）：原生产配置只有周末谷价，已补齐夜间 18:00–09:00 和午间 12:00–14:00 两条谷价；周一至周五仅 09:00–12:00、14:00–18:00 为高峰，周末全天低谷。基础价与谷价均保持原值。管理接口及库内回读为三条，计费规则边界测试通过，无需发布程序。备份及修改记录见 [现役部署](deploy.md)。

系统设置标签页（2026-10-23，✅ 已发布 DMIT）：复用定价页的顶部标签交互，运营设置 / 支付设置分开切换，默认运营设置，URL `?tab=payments` 支持直达和刷新保留；支付配置按需加载，切换保留表单。页面使用与定价页一致的内容宽度。前端类型检查/构建、中英文、默认标签、切换与刷新、375px 布局检查通过。无后端或数据库改动，保留现有支付配置。

多支付服务（2026-10-23，✅ DMIT 应用已发布；DMIT EPay 真实付款验收通过）：五种适配、支付配置与版本、USD 充值订单、原子入账及唯一流水、钱包报价和分页记录、管理员验收入口已实现。新增 schema 13；旧库余额和流水保留，重复迁移通过。独立库完整测试、支付并发 race 检测、前端类型检查和构建通过。协议模拟覆盖五家支付创建、错误响应及签名、金额/币种、环境、税费、重复通知；数据库和接口覆盖并发扣费、事务回滚、超时、提前通知、查单补齐、旧凭据和关闭后到账。Pancake 目录读取和显式创建/发布商品均有测试。DMIT 用现有 aumif 完成 EPay CNY 6.70 → USD 1 的真实付款，通知自动入账且唯一流水、重复核对不重复加钱，已开放 DMIT 充值；其余四种未做真实付款。使用及限制见 [支付接入](payments.md)，发布和真实验收状态见 [现役部署](deploy.md)。

EPay 环境选择（2026-10-24 ✅ 发布到 DMIT）：EPay 表单固定显示“生产”，保存和验证请求均提交生产环境；后端拒绝 EPay 测试环境配置，其他支付服务的测试环境和管理员“测试支付”验收入口保留。`make test`、支付/API 测试及前端构建通过；无数据库迁移，未改商户配置。该次发布程序 SHA-256 为 `2eb1ccb6f5266fe8dc1685fe30dd92a39f44020f3620edde1004e876d27fdffa`，DMIT 服务、公网健康检查及前端资源均通过，现役版本与发布步骤见 [现役部署](deploy.md)。

注册管理（2026-10-24，✅ 已发布 DMIT）：系统设置增加手动添加、注册码注册和暂未开放的邮箱注册选项。管理员可批量生成 1–100 个一次性注册码、查看状态并撤销未用码；明文只在生成时返回，数据库仅存哈希。注册码注册会创建普通账号、加入 default 用户分组并自动登录，核销与账号、会话创建在同一事务内；手动模式关闭自助注册。新增 schema 14，邮箱注册仍不可用。全量后端测试、前端类型检查与构建、Go 程序构建通过；DMIT 公网注册状态为关闭，现役运行基线见 [现役部署](deploy.md)。

System One 接入（2026-10-22 本地完成，2026-10-23 ✅ 发布到 DMIT）：迁移 `0009` 新增独立渠道地址，加入 TypeSafe / Nace 模板、`/v1/systemone` 透传与用量解析、模型拉取和非流式冒烟测试；管理端及用户端展示协议入口。全量 Go 测试、前端类型检查和 `make build` 通过（构建使用本机已有的 WSL Node 22.22.3）。已验证真实响应样本、鉴权和失败不扣费、529 重试与只结算一次、完整 / 缺失用量、渠道配置读写；两家真实上游的 `noul` / `choice` / `score` 请求经本地最终构建成功，日志金额与输入单价精确一致。2026-10-23 DMIT 发布后 schema 为第 9 版；模板与入口已上线，未自动创建生产渠道。浏览器检查模板切换、地址预填、渠道测试和用户模型页通过。详情及复验步骤见 [System One 接入记录](research/systemone.md)。

标准渠道模板（2026-10-23 ✅ 发布到 DMIT）：新增一个根地址输入，自动生成 Chat、Messages、Responses 三个 Base URL；同一地址展开逻辑供保存、冒烟测试和模型拉取使用，编辑可还原根地址，转为自定义时保留展开地址。四项根地址单测、全量 Go 测试、前端类型检查和构建通过。DMIT 用渠道 15 已保存的 key 对 `api.kinght.top` 三个完整 URL 实际请求均 HTTP 200。发布前备份，DMIT 健康检查和公网资源均通过；无数据库迁移。现役版本与运维步骤见 [现役部署记录](deploy.md)。

TypeSafe / Nace 模板显示（2026-10-23 ✅ 发布到 DMIT）：模板选择器说明只显示 `System One`；协议地址区只显示 System One 地址行，隐藏空的 Chat、Messages、Responses 行；通用切换提示也不显示。其他模板和后端协议处理不变。`go test ./internal/api`、前端类型检查、前端构建和后端构建通过；无数据库迁移。现役版本与运维步骤见 [现役部署记录](deploy.md)。

渠道冒烟测试交互（2026-10-23 ✅ 发布到 DMIT）：点击“测试”先选协议，按模型单测或批量测试所选协议下的全部模型；弹窗展示单项结果。每次最多批量 20 个模型，后端并发限制保持 3。前端构建和 `go test ./internal/api` 通过；无数据库迁移。现役版本与运维步骤见 [现役部署记录](deploy.md)。

系统设置板块（2026-10-23 ✅ 发布到 DMIT）：运营设置提供“显示汇率”；支付设置提供默认关闭的“开放用户充值”开关，保存到现有 settings 表，五种支付接入进度见本节开头。汇率和开关可独立保存，兼容旧客户端只提交汇率。独立测试库运行 `make test`、前端类型检查与构建、程序构建通过；DMIT 用现有 aumif 账户验证设置接口返回汇率 6.7、充值关闭，临时验证会话已删除。无数据库迁移。现役版本与运维步骤见 [现役部署记录](deploy.md)。

API 接入地址（2026-10-24 ✅ 已发布 DMIT）：运营设置可编辑当前部署的完整 API Base URL；默认由该实例 `LINGSHU_PUBLIC_URL` 加 `/v1` 得出，保存后写入现有 settings。API keys 与概览页面从用户接口读取同一值并生成各协议地址；支付回调仍使用独立的 `LINGSHU_PUBLIC_URL` 根地址。DMIT 显示 `https://gateway.piqode.com/v1`。现役版本与运维步骤见 [现役部署记录](deploy.md)。

用户钱包入口及消费统计（2026-10-24 ✅ 发布到 DMIT）：用户区第五项新增“钱包充值”，页面顶部并排展示当前余额和累计消费金额，累计金额按当前用户全部请求日志汇总，移动端上下排列；沿用货币偏好和显示汇率，普通用户与管理员均可访问。进入时刷新余额和累计消费。全量 Go 测试、前端类型检查和构建通过；累计汇总测试确认覆盖所有分页并按用户隔离。无 schema 变化；现役版本与运维步骤见 [现役部署记录](deploy.md)。

用户备注与弹窗精简（2026-11-01 ✅ 已发布 DMIT）：用户编辑弹窗在密码下方新增「用户备注」（迁移 `0016_user_note` 给 `users` 加 `note` 列，上限 500 字，服务端去空白，空串清空），只由管理端用户列表接口返回，`/api/me` 不含，成员看不到。额度调整区的「备注」改名「额度备注」，并去掉弹窗内的「最近调整」流水列表（流水照旧写库，仍可在账户日志与全站日志查看，接口保留）。`GOFLAGS=-count=1 make test` 全绿（新增 `TestUserNote` 覆盖写入、去空白、清空、超长拒绝和不泄漏给成员），前端类型检查与构建、Go 程序构建通过；迁移在本地库重复执行确认幂等。已发布 DMIT，线上 schema 升到 `0016_user_note`，公网首页与入口资源哈希与干净构建一致，发布凭证见 [现役部署](deploy.md)。

上游余额查询（2026-10-27 ✅ 已发布 DMIT）：取消上游余额估算，渠道列表「额度」列改为按需查询。删除成本系数、充值 / 校准流水、每小时自动校准和逐请求上游成本；迁移 0015 删除 `upstream_accounts`、`upstream_account_entries` 两表及 `channels.upstream_account_id`、`request_logs.upstream_account_id`、`request_logs.upstream_cost`，渠道新增 `balance_detail` / `balance_checked_at` / `balance_error`。查询支持 DeepSeek、Moonshot、OpenRouter 三个模板，结果按厂商原始币种保存，不做汇率换算；失败保留上一次的数字并记错误。全量 Go 测试、前端类型检查与构建、本地浏览器检查（列表、弹窗、手机宽度）通过；DMIT 迁移到 `0015_channel_balance`，生产实测三个渠道查询成功，发布凭证见 [现役部署](deploy.md)。

| 项 | 状态 | 说明 |
|---|---|---|
| 登录防护 | ✅ | 按用户名 / IP 计数，失败后工作量证明人机验证，再多锁 15 分钟；新密码至少 12 位；失败写服务日志 |
| 渠道页 | ✅ | 厂商图标、去掉 key 列、ID 列、拖拽排序、额度查询、标准多协议根地址模板 |
| 手机端 | ✅ | 侧边菜单收进抽屉、表格左右滑动、卡片两列 |
| 余额查询 | ✅ | 点开渠道额度按需查一次；DeepSeek、Moonshot、OpenRouter 有接口，其余显示「—」；只显示，不参与计费 |
| 标志 | ✅ | 玉琮俯视（`docs/design/`） |
| 定价页 | ✅ | 模型定价 + 分组设置合一；"渠道负责拿到算力，定价负责怎么分发" |
| 价格规则 | ✅ | 按输入长度、生效日期、周末和 UTC+8 时段 |
| 美国模型 | ✅ | Claude、GPT、Gemini 4 Argon、Grok 4.7、Muse Wonder 共 11 个，支持经 OpenRouter 接入；Claude / GPT 长上下文阶梯已配，后三个待查 |
| 渠道代理 | ✅ | 每个渠道可单独配 socks5 / http 代理 |
| 告警通知 | 待做 | 服务宕机、上游余额低于提醒线、用量异常 → 邮件 |
| 接入说明 | 待做 | 建 key、Claude Code / Codex / Cherry Studio 配置、常见坑 |
| 操作记录 | 待做 | 谁在什么时候改了价格、开关、渠道、余额（kimi-k2.7-code 被停用查不到是谁） |
| 角色和用户分组拆分 | ✅ | 角色只管后台权限；用户分组控制服务分组访问。旧逐用户授权迁移为用户分组规则；服务分组支持启停及所有用户 / 指定用户分组范围 |


#### 用户编辑与改名（2026-10-23）

用户表右侧统一“编辑”入口；编辑窗口支持修改用户名、留空不变的密码重置、用户分组和单独确认的额度调整，余额流水保留。PATCH `/api/admin/users/{id}` 支持用户名和用户分组更新，服务端清理用户名首尾空白、拒绝空用户名，重复用户名返回 HTTP 409；用户资料、密码和用户分组在同一数据库事务更新。无数据库迁移。前端类型检查/构建和 Linux amd64 程序构建通过；本轮未运行测试套件。

用户启停与流水隔离（2026-10-25 ✅ 已发布 DMIT）：列表显示状态标签；编辑弹窗中资料、启停状态与可选额度调整统一由右下角“提交”保存，取消不生效，提交停用需确认，不能停用自己。PATCH `/api/admin/users/{id}` 新增可选 `balance_adjustment`（mode 为 add/set、amount 为十进制字符串、currency 为 USD/CNY、note 为备注）；不传则不调余额，人民币由后端 decimal 换算。资料、余额、流水与会话失效在同一事务内处理，设为余额按锁定后的实际余额算差额，零差额不记流水。保留流水查询的请求隔离、加载、空记录和失败重试。无数据库迁移。独立测试库 `make test`、前端类型检查与构建通过；回归覆盖统一保存、失败回滚、币种换算、留空与零额、重名校验、并发扣减，以及浏览器中的取消、确认、失败保留草稿、中英文和手机布局。浏览器脚本 `web/tests/users.browser.cjs` 需在可解析 playwright 包且已安装 Chromium 的 Node 环境运行，会自行启停本地 Vite，也可通过 `USERS_TEST_URL` 指定已有本地服务。未修改线上账号状态；现役发布凭证见 `docs/deploy.md`。

Anthropic Platform 官方模板（2026-10-24 ✅ 已发布 DMIT）：新增 Anthropic 官方 API 预设，根地址为 `https://api.anthropic.com`，只提供 Messages 协议和官方模型列表获取。当前没有创建渠道或保存 API key；管理员选用模板后再自行填写凭据和映射模型。无数据库迁移。

Google Gemini 官方渠道（2026-10-24 ✅ 已发布 DMIT）：新增 Google AI Studio 预设，走 Gemini OpenAI 兼容 Chat Completions，支持模型列表。DMIT 新增启用渠道 `Google AI Studio`，映射站内零价模型 `gemini-3.8-flash`（仅 Chat、Official API 分组）。无数据库迁移。

#### 统一账户日志（2026-10-25 ✅ 已发布 DMIT）

全站日志与用户“账户日志”统一查询调用、在线充值及额度调整，复用原请求表、余额流水及订单，在数据库合并分页。type 支持 all/request/topup/adjustment；不传保持旧接口语义。独立 total 控制分页，消费和 tokens 仅统计调用，充值到账和额度净调整独立计算。普通用户强制限定自身并隐藏上游信息，订单只返回摘要。历史零额与极小金额保留，详情提高精度。无数据库迁移，也不修改扣费、入账事务。独立测试库 make test、类型检查、前端构建及管理员中文／成员英文手机浏览器回归通过；测试覆盖分页、分类、隔离、重复通知、订单脱敏及延迟响应。浏览器脚本为 web/tests/activity-logs.browser.cjs，运行条件同用户编辑回归脚本。

统一日志现役提交、备份及只读登录验收见 `docs/deploy.md`；未制造生产充值或余额调整，验证会话已清理。

日志体系重构 · 第一次发布（2026-11-05 ✅ 已发布 DMIT）：全站日志与账户日志分为「调用日志」（默认）和「操作日志」两个标签，`?tab=operations` 可直达并在刷新后保留。调用日志列为时间、（用户）、Key、服务分组、模型、（渠道）、状态、输入 / 输出（次行缓存命中率）、首字 · tok/s（次行总耗时）、花费；汇总为花费、请求数、输入 / 输出 tokens、整体缓存命中率。操作日志暂含充值和额度调整（接口新增 `type=balance`），第二次发布接入全部管理写操作。迁移 `0017_log_group_name` 补服务分组名快照。`make test` 全绿（新增分组删除后保留名称、缓存汇总、balance 筛选断言），前端类型检查与构建通过，浏览器回归 `web/tests/activity-logs.browser.cjs` 已按新交互重写并通过（运行需 `NODE_PATH` 指向含 playwright 的 node_modules 且浏览器版本匹配）。发布凭证见 `docs/deploy.md`。待办：从备份补回 1995 条已丢失分组名的历史日志（待确认）。

日志体系重构 · 第二次发布（2026-11-05 ✅ 已发布 DMIT）：新增 `operation_logs`（迁移 0018），每次状态变更与业务改动同一事务写一行；变更列表由改前 / 改后快照比对得出（`internal/store/operations.go`），密钥类字段只标“已更换”，没有变化的保存不记。覆盖用户、用户分组、服务分组、模型定价、渠道、Key、系统设置、支付配置、注册码、改密码、注册、余额调整、充值到账（后者强制记为系统）。操作人由登录中间件放入 context（`store.WithActor`）。Key 的名称 / 启停 / 分组与限额改为同一事务。成员只见影响自己的记录，用户备注在服务端剔除。防漏记测试 `TestOperationLogCoverage` 扫描全部写路由，未登记也未豁免即失败；`TestOperationLogRulesAndVisibility` 覆盖无变化不记、失败回滚不记、成员可见性和筛选；`store.TestTopupCreditOperation` 覆盖系统入账与重复通知。前端操作日志标签显示操作人、操作、对象、变更摘要，点开看逐字段改前改后，可按对象类型筛选。`make test`、类型检查、构建与浏览器回归通过。发布凭证见 `docs/deploy.md`。

日志细节补充（2026-11-05 ✅ 已发布 DMIT）：调用日志「模型」列升级为「请求」（模型 + 协议 · 流式 · 推理强度），新增访问者 IP（管理员列表、成员详情），表格过宽时表内左右滑动；输出速度改按可见 token 且排除一次性到达；模型定价表加 ID 列。修正取 IP 只信回环地址导致线上全为 Caddy 容器 IP 的问题。迁移 0019。`make test`、类型检查、构建及浏览器回归（连跑 3 次）通过，发布凭证见 `docs/deploy.md`。

CI 与自动发布（2026-11-05 ✅ 已启用）：PR 和推送到 main 跑 Go 测试（临时 PostgreSQL）、`go vet`、前端类型检查与构建、三个浏览器回归；main 上 CI 通过后 GitHub 构建并发布 `main-latest`（成品、哈希、清单）；DMIT `lingshu-deploy.timer` 每分钟拉取，单独备份、替换、健康检查、失败回滚，破坏性迁移暂停等确认，纯文档 / CI 改动不发布。首次 `f2d9211`（21 秒，含等待流式请求结束）与 `0e92d08`（3 秒）自动发布均核对通过。手动发布保留为备用。见 `docs/deploy.md`「自动发布」。

概览页改版（2026-11-05 ✅ 已发布 DMIT）：余额卡带充值 / 联系管理员与低余额提醒；「开始使用」四步自动打勾、完成后收起；「接入」按工具分 Magpie（一键导入）、Claude Code、Codex、SDK，配置按官方文档核对；创建 key 弹窗可连同 key 导入 Magpie。内容在 `web/src/guide.ts`，以后改为后台自定义。新增 `web/tests/overview.browser.cjs`。发布凭证见 `docs/deploy.md`。

商业中转定位（2026-11-05 ✅ 已发布 DMIT）：现有功能（预付余额、在线充值、分组倍率计费、调用 / 操作日志）作为「商业中转」模式的第一个阶段性成果；系统设置中商业中转为当前模式，公司团队网关标“开发中”。迁移 0020。同次发布用户列表启用状态筛选。下一阶段：公司团队网关专用功能，需求待确认（预算替代余额、部门 / 项目成本分摊、企业账号登录、原始内容留存、DMIT 是否长期作为商业中转实例）。

用户页与用户分组入口（2026-11-05 ✅ 已发布 DMIT）：用户表改为 ID、用户（含备注）、角色标签、可用服务分组、余额、最近调用、状态；角色改到编辑弹窗并可预览可用服务分组；用户分组管理挪到「定价 → 服务分组」。管理端用户列表新增 `last_used_at`。无迁移。`make test`、构建、两个浏览器回归通过；`web/tests/users.browser.cjs` 按 11-01 改版后的页面重写。发布凭证见 `docs/deploy.md`。待办：按用户实际需要把部分服务分组改为“指定用户分组”（线上目前全部对所有用户开放）。

混元 Hy4 正式版（2026-11-05 ✅ 线上生效）：新增站内模型 `hy4`，价格按中国站刊例价 ¥6 / ¥18 / 缓存命中 ¥0.3 除以现行汇率 6.7，得 $0.895522 / $2.686567 / $0.044776，缓存写入 0，与 `hy4-preview` 同价。映射到 Hunyuan 渠道（渠道 11，Official API 分组），同名映射上游模型 `hy4`。经网关实测 chat 与 messages 两种协议都成功，上游模型为 hy4，26 输入 / 16 输出 token 扣费 $0.0000662686，与价格换算一致；验证用临时 key 已删除。`hy4-preview` 保留，上游仍标 online。无代码改动、无迁移、无发布。

服务分组 Relay-GPT 下线（2026-11-05 ✅ 线上生效）：该分组已无渠道，第三方中转渠道与自用 key 均已迁到 `Third-party Relay`，随即删除分组。删除前把 lsh 的 key「dddd」从 `Relay-GPT` 迁到 `Third-party Relay`——`api_keys.group_id` 外键没有级联，key 仍指向已删分组会导致删除被拒。删后现存 5 个分组：default、Official API、Cloud Providers、Account Pool、Third-party Relay；该 key 倍率由 0.2 变为 1。历史请求日志的 `group_id` 按外键置空，金额、倍率、模型保留。无代码改动、无迁移、无发布。

超级管理员（2026-11-06 ✅ 已发布 DMIT）：`287eb11` 含迁移 0024（删旧角色 CHECK 约束），被自动发布判为破坏性而暂停，经用户确认放行；发布前备份 `lingshu-deploy-20261106T043214Z-287eb11.dump`。核对：schema 0024，aumif（id 1）为超级管理员，另两个已停用的管理员不变，`/healthz` 正常、无 ERROR、发布后调用成功。若需回滚到旧版本，旧程序不认 `super_admin`，需先把 id 1 改回 `admin`。随后修正破坏性判断，只把删表、删列、`TRUNCATE`、`DELETE FROM` 算作破坏性（见 `docs/decisions.md`「CI 与自动发布」）。

GPT Fast 计费（2026-11-06 ✅ 已发布 DMIT）：模型加「Fast 倍率」（迁移 0025，`models.fast_multiplier` 和 `request_logs.service_tier`）。chat / responses 请求写 `service_tier` 为 fast 或 priority 时，开放了的模型按“规则价（含长上下文）× 倍率”计费，被上游降级按标准价；没开放的去掉档位，按标准处理；Ultrafast 一律去掉。预扣同样乘倍率。成员价格页显示 Fast 价，调用日志标档位。规则见 `docs/decisions.md`「GPT Fast 计费」。新增 `TestGPTFastTier`，覆盖未开放、Fast 加长上下文、responses 流式、降级、标准请求、Ultrafast；`web/tests/models.browser.cjs` 加 Fast 价展示和管理端清空倍率。`0a8050d` 自动发布：新的破坏性判断下 0025 不算破坏性，没有暂停；发布前备份 `lingshu-deploy-20261106T054552Z-0a8050d.dump`。随后用临时管理员会话经管理接口给 4 个 GPT 模型（id 12、16、17、18）开 ×2，与 OpenAI 官方一致；操作日志只记了 Fast 倍率一项变化，价格和长上下文规则不变。真实调用核对（gpt-6-luna，Official API 分组，OpenAI Platform 渠道，临时 key 限额 $0.01，用后删除）：chat 写 `priority`，上游返回 priority，记 fast，扣 $0.000006；不写档位，上游返回 default，扣 $0.000003，用量同为 10 / 4 token，正好两倍；responses 流式写 `fast`，上游返回 priority，按 Fast 计费。

调用耗时拆分（2026-11-06 ✅ 已发布 DMIT）：日志新增读体和发往上游时刻（迁移 0026）；首字改为从发给上游算起；详情拆成读体、网关处理、首字、转发、总耗时；列表在读体达到 0.5 秒时提示。新增 `TestTimingBreakdown`（客户端上传中途停 200ms，上游 150ms 后才回首字）；`web/tests/activity-logs.browser.cjs` 加了拆分显示和旧日志兼容。口径见 `docs/decisions.md`「日志体系重构」。`f8ca3b3` 自动发布，发布前备份 `lingshu-deploy-20261106T063332Z-f8ca3b3.dump`。上线后 8 条真实流式请求（gpt-6.1-sol，chat）：读体 0–56ms，网关处理 44–352ms（多数 50ms 左右），首字 2.4–20.8s，转发 6.8–42.5s。读体很小，是因为请求先经 Cloudflare，Cloudflare 收完整个请求体才转给源站，用户自己的上传时间算不到我们这边；所以灵枢的读体只反映 Cloudflare 到 DMIT 这一段。另有 4 条的转发几乎等于首字，说明上游把内容攒好一次性发出，和 11-05 观察到的中转渠道行为一致。

备份清理与保留策略（2026-11-06）：每日备份由“最近 14 份”改为分层保留（14 天每天、8 周每周、6 个月每月）；发布脚本发布成功后旧版本只留最近 5 套，并清掉暂停 / 放行标记；只改 `deploy/` 不再触发发布。保留策略表见 `docs/deploy.md`「备份、恢复与回滚」。只改 `deploy/` 的 `3f77a27` 按新规则没有发布。新脚本手动装到 DMIT，哈希与仓库一致，原脚本留在 `/var/backups/lingshu-*.script-before-20261106`。清理前用发布前备份 `lingshu-deploy-20261106T063332Z-f8ca3b3.dump` 恢复到临时库演练：哈希一致，21 张表行数与线上一致（调用日志少的 55 条是备份之后的新请求），演练库用后删除。清理范围：
- `/opt/lingshu` 删掉 50 套旧版本，留最近 5 套，778MB 降到 88MB。
- `/var/backups/lingshu` 删掉 10-23 至 10-25 的手动备份和 `.env` 副本（25 个文件，对应 schema 14 及以前，已被后续备份覆盖）。
- 删除 2 个旧恢复演练库，以及 287eb11 的暂停 / 放行标记。
- 手动跑一次新备份脚本，每日备份按日去重后剩 11-01 至 11-06 每天一份；发布前备份 10 份；目录 4MB；磁盘可用从 7.4G 升到 8.1G。
- 安装基线 `/var/backups/lingshu-dmit-copy-20261023/` 保留。

待定：异地备份。

充值并入操作日志（2026-11-06）：日志只留调用日志、操作日志两个标签；发起在线充值记“发起充值”，订单状态实时关联（迁移 0027 补记已有订单）；去掉 `GET /api/admin/topups`。顺带修了按“兑换码”筛选操作日志报 400 的问题：接口白名单漏了 `redeem_code`。测试：`TestTopupOrdersInOperationLog` 取代原订单筛选测试；`activity-logs.browser.cjs` 改为检查只有两个标签、发起充值的实时状态和旧链接。规则见 `docs/decisions.md`「充值订单与兑换码」。

渠道连接状态（2026-11-06）：渠道列表去掉模型列，加“连接状态”（最近 24 小时成功率与次数、首字和速度中位数、缓存命中率、冷却中）；调用日志新增 `failed_channel_ids`（迁移 0028），换渠道成功的请求也把前面失败的渠道计入失败。测试：`TestChannelStatsCountFailover`（换渠道、断流、原样 400、用户断开、首字 / 速度 / 缓存口径）；新增 `web/tests/channels.browser.cjs` 并加入 CI。口径见 `docs/decisions.md`「渠道连接状态」。下一步：渠道质量与智商。

OpenCode Zen 原生渠道（2026-11-07 ✅ 已发布 DMIT，PR #29 接替 Codex 的 #21）：内置 `opencode-zen` 模板和独立 Go TLS 客户端，直连官方 Chat 入口；免费模型补充编码上下文、占位工具和会话，非流式客户端收到完整 Chat JSON，沿用原有路由、计费和日志。合并 main 后用户新给的 key 实测上游 10 个免费模型全部免费通过（此前 429 是旧 key 被限流）。按用户要求先只上 `deepseek-v4.1-flash-free`（每把 key 一个渠道、专用分组；第二把 key 上游报 401，后缀比另两把少一位），经网关临时 key 实测流式、非流式都成功，费用 0，临时 key 已删。线上现状（2026-11-07 用户自行调整后核对）：只留一个渠道 `OpenCode Zen`（id 32，第一把 key，Cloud Providers 分组），映射 `deepseek-v4.1-flash-free`（零价）和站内 `GLM-5.3-Flash` ← 上游 `glm-5.3-flash-free`（站内按 GLM-5.3-Flash 原价收费）；我建的另两个渠道和 `OpenCode Free` 分组已被用户删除。接入细节见 [OpenCode Zen](research/opencode-zen.md)。

模型检测 · 试验阶段（2026-11-06）：本机脚本 `scripts/probe/probe.py` 按 `internal/probe/data/suite.json`（第 1 版）检测分词指纹、单词指纹、数学题、大海捞针、鹈鹕（结构检查表和腿部测量 `legs.js`）。用用户的官方账号（本机 Magpie `codex/*`）给 gpt-6.1-sol、gpt-6-astra、gpt-6.1-terra、gpt-6-luna 建了两轮样本（`internal/probe/data/baselines/`；第二轮未跑大海捞针，astra 第二轮的鹈鹕因额度中断）。单词指纹和最难的数学题都能把 terra、luna 和 sol、astra 分开，sol 和 astra 分不开；可疑阈值 0.40。中转 咔咔 的 sol、astra 未见掺水。题库已扩到 195 题（第 2 版），四个型号都跑完新题（含补跑的希腊字母、表情符号两题），答案分布在 `fingerprint-distributions.json`。待办：推理强度对鹈鹕腿的影响（high / xhigh）。口径见 `docs/decisions.md`「模型检测」。

模型检测页面 · 第一版（2026-11-07）：管理端新增「模型检测」，选渠道和模型发起检测，后台运行，逐项给出结论和请求质量观察（迁移 0029 `probe_runs`；`internal/probe`、`relay.ProbeChat`、`/api/admin/probes`）。检测题和官方样本从 `scripts/probe/` 挪到 `internal/probe/data/`，编译进程序，本机脚本读同一份。测试：`internal/probe` 单元测试（和脚本算法对齐、模拟上游识别真 sol / terra 冒充 / astra 冒充）、`TestProbeRun`（发起到入库、请求伪装、工具调用分片拼接、不写调用日志、重启标失败）、`web/tests/probes.browser.cjs`。待办：知识时效题库和样本；上线后在 咔咔 上实测，确认注入的提示词不会让指纹误判。

模型检测 · 实测与改进（2026-11-07）：线上检测 咔咔 的 gpt-6.1-sol，第一次最像 luna、复测像 sol，基准输入不同，确认号池里有上游拿 luna 冒充 sol（用户自行处理该渠道）；对照组发现 OpenAI Platform 的 gpt-6-luna 映射到 gpt-5.6-luna（用户已改）。改进：一次检测用 4 个会话编号并分会话评判、报告上游混用；工具调用题用 `none` 推理强度；推理强度两档比较改为参考（官方校准见 `docs/decisions.md`）。新增 `TestRunCatchesMixedPool`。

NVIDIA 模板（2026-11-07）：新增 `nvidia` 模板（只有 Chat，`https://integrate.api.nvidia.com/v1`，可拉取模型列表）；NVIDIA、OpenCode Zen 加上渠道图标（lobehub-icons 1.95.1）。已发布 DMIT（d8da83b），线上 NVIDIA 渠道（id 31）原来没选模板，只把模板字段改为 `nvidia` 以显示图标。

模型检测加回档位（2026-11-07）：发起检测可选快速（指纹 40 题 × 4 次）或完整（区分度 ≥ 0.3 的指纹题全上 × 6 次），检测记录加“档位”列；浏览器测试改为选完整档。已发布 DMIT（66d44c9）。

待办：GitHub 给 `main` 设分支规则（禁删、禁强推、必须走 PR、要求两项 CI 通过、审批数 0、管理员仅 PR 可跳过），已向用户建议、未设置。已确认只改文档的 PR 也会跑 CI（PR #32），要求检查通过不会卡住文档合并。

> 注：上面最后一条“GitHub 给 main 设分支规则”已于 2026-11-07 由用户在 Rulesets 里设好（规则名「分支保护」）。

### 上游中文报错导致日志丢失（2026-11-07 ✅ 已发布 DMIT，PR #35）

上游报错按字节截断会切在汉字中间，写请求日志被 PostgreSQL 拒绝，整笔结算回滚：日志丢失、预扣冻结不释放。14 天内发生 3 次（均 cost=0，没有算错账），最近两次是 hvoy 测 claude-fable-5-1 时渠道 kirisame-claude0.7 返回中文 429。修复：`relay.truncate` 用 `strings.ToValidUTF8` 去掉残字节和上游原文的非法字节；新增 `TestLongChineseUpstreamErrorIsLogged`（修复前复现失败）。`558c089` 06:34 UTC 自动发布，发布前备份 `lingshu-deploy-20261107T063407Z-558c089.dump`；健康检查正常，aumif 卡住的冻结 $0.8256 随重启清零，发布后无 ERROR。

### 大海捞针与 Claude 协议检测（2026-11-07）

完整档加大海捞针（GPT、Claude 都做，编号和句子每次随机，提示词只存开头和长度）；claude-opus-5-5 开放协议层检测（`relay.ProbeMessages` 伪装 Claude Code 走 Messages，`internal/probe/protocol.go` 评判协议规范、推理、工具、指令、文档与原样输出）。上线前在 DMIT 用 kinght claude0.8 实测：协议特征、PDF、尖括号原样、工具调用都正常；thinking 签名回传（普通多轮、工具调用循环，原样 / 篡改 / 伪造 / 删除）全部 200 且输入 token 不变，判断依据不足，未上线该项。官方渠道 18 余额不足，kirisame 号池 503。测试：`TestNeedleInFullPreset`、`TestProtocolCheckForClaude`、`TestProbeMessagesDisguiseAndParse`（按 kinght 真实响应构造）、`probes.browser.cjs` 加 Messages 渠道和 Claude 选项。

线上验收（`ca5bdb5`，含 PR #39 大海捞针按分词器定长度、记下 Claude 流中报错）：
- 首轮（`dfd5152`，检测 10）Claude 大海捞针达 20.1 万 token，上游回 200 后在流中报错，检测误判为编号没找到、协议规范连带不通过，由 #39 修正。
- 检测 11，kinght gpt-0.16 · gpt-6.1-sol 完整档 93 分：大海捞针 92577 token 三个编号全找到；结构化输出遇渠道 Cloudflare 524；会话 1 基准 28 token、其余 4391，渠道混了官方 API 和 Codex 号池两种上游；535 个流里 29 个没正常结束。
- 检测 12，kinght claude0.8 · claude-opus-5-5 完整档 67 分：协议规范通过（11 个响应全部符合官方格式）；大海捞针（约 10 万 token）上游流中报 “Upstream access forbidden”，渠道不支持长上下文；推理两次 0/2、系统提示“只回某词”两次都没守住，没有官方样本，暂记需关注。
- 本地 Codex 0.160（Responses 协议，`model_auto_compact_token_limit=2000`）经灵枢触发两次自动压缩均成功：压缩请求走 `/v1/responses`、带 `remote_compaction_v2`，不调 `/responses/compact`，灵枢透传即可。Codex 启动时会请求 `gpt-5.6-luna`、`gpt-5.6-terra`，站内没有这两个模型，返回 404，不影响主流程。

### 按质量调整 GPT 路由（2026-11-07）

Third-party Relay 分组原来 kinght gpt-0.16、咔咔-gpt0.18、ai8-gpt-0.15 都在优先级 0，同档随机，约三分之一请求落到咔咔。检测结论：ai8 两次 92、93 分（真 sol，但每个请求多注入约 1.4 万 token）；kinght 93、83、79 分（号池混用，部分会话像 luna / terra）；咔咔两次像 luna。经管理接口改为 ai8 优先级 10、咔咔停用（操作日志 76、77），kinght 保留 0 档兜底；改前后逐字段对比只有这两处变化。停用后 gpt-6-sol 只剩 kinght（14 天 2 次调用），其余 GPT 模型都有 ai8。随后用户把 kinght gpt-0.16、kinght claude0.8 也停用：GPT 只走 ai8（没有兜底渠道），gpt-6-sol 没有可用渠道；Third-party Relay 分组不再提供 Claude，Official API（Anthropic Platform 余额不足）和 Account Pool（kirisame 号池无可用账号）也暂时不可用。

### 检测里的断流记成失败（2026-11-07）

用户在 kinght gpt-0.16 上跑完整档，进度长时间显示 0%：536 个请求里 38 个流一个字没回、约 2 分钟后断开，占住 6 个并发位，整次检测用了约 11 分钟（93 分），不是卡死。但这些空流原先被当成正常回答，空答案算进了单词指纹。改为：Chat / Messages 检测请求的流既没有结束标记也没有结束原因时记成失败；检测记录列表的进度从取整百分比改为“已完成 / 总数”。新增 `TestProbeHungStreamIsError`。

### 三个 GPT 中转的检测复盘与删除 dong（2026-11-07）

用户按检测结论给渠道命名（ai8“缓存偏低”、kinght“混池波动”、dong“偶发降智”）后请求复核，汇总 14 条检测（剔除 2 条渠道额度用完的 0 分、1 条被发布打断）：
- kinght gpt-0.16（83、79、93、93、100、93）：混池属实，基准输入 token 在 22 / 28 / 4227 / 4391 / 22427 / 29980 之间跳；中午一次分词 0/12、零宽水印，一次部分会话像 luna / terra；下午后稳定但每次 19–38 个流卡住。保留为兜底（优先级 7）。
- ai8 gpt0.15（92、93）：模型正常；同口径检测缓存 66–73%（另两家 83–97%），真实流量约 90%；每个请求多注入约 1.4 万 token；14 号检测时渠道余额用完全部 403。保留为主渠道（优先级 10）。
- dong gpt0.15（86、79、93）：指纹三次都离官方 sol 0.54–0.61（正常 0.25–0.30），注入量与官方 Codex 一致，排除注入影响；推理强度反常（low 推理 1034–1263 token，high 只有 425–437）；推理题 3/4、2/4、4/4；首字约 7 秒。判断不是原版 sol 或推理强度不受控，用户删除该渠道（操作日志 101）。

### Claude 检测接入官方样本（2026-11-07）

`scripts/probe/probe.py` 加 `--protocol messages`（Claude Code 请求形态）、`--provider`（OpenRouter 锁定服务方）、`--name`、`--math-kinds/-repeats/-effort`，key 可走环境变量 `PROBE_KEY`。在 DMIT 用 OpenRouter（锁定 Anthropic）采 claude-opus-5-5（分词、单词指纹 195 × 6、难题 4 类 × 3）和 claude-sonnet-5-5（分词、单词指纹），约 $0.8。检测按家族分开比（`Family`、`FamilyModels`、`SeparatingPrompts(…, family)`，GPT 题池仍 74 道）；Claude 有样本时加分词、单词指纹，推理按官方正确率和推理量判，指令层级守不住直接不通过；接口只列出能正确检测的型号（GPT + Claude 检测名单）。测试：`TestClaudeWithBaseline`、`TestJudgeThinkingWithBaseline`，原协议检测测试改用测试专用的无样本型号。

上线（`c58945a`）后两次快速档验证：检测 34 kirisame 100 分（分词 12/12、指纹最像 Opus 0.19、4 个会话一致、推理 2/2、守住系统提示，基准 42 token 与官方相同）；检测 35 kinght claude0.8 57 分不达标——协议格式 186 个响应全部符合（hvoy 给它 100%），但分词只有 3/12 和官方一致、指纹离 Opus 0.80 且一个会话像 Sonnet、推理 1/2、系统提示没守住、基准 68 token。说明协议层全过不代表是原样的 Opus，智能层把它拦下了。

### 厂商筛选、公告、USDT 占位（2026-11-07）

模型定价加厂商筛选（`vendorOf`，`?vendor=`）；运营设置加公告（`announcement` 设置项，`/api/me/endpoints` 返回，概览页顶部显示，邮箱可点）；支付设置加 USDT（BEpusdt）“规划中”占位。测试：`TestAnnouncement`（默认空、去空白、成员可读、超 500 字拒绝、成员不能改、留空不显示），`models.browser.cjs` 加厂商筛选，`overview.browser.cjs` 加公告。

### 模型定价筛选改为搜索框加厂商下拉（2026-11-07）

厂商分段按钮在十几个厂商时出横向滚动条，改成工具栏：搜索框（模型名或厂商名）、厂商下拉（图标 + 数量，`?vendor=` 保留）、添加模型按钮靠右。`models.browser.cjs` 改为验证搜索、下拉选项顺序和数量、网址保留、清空恢复。

### 渠道多 key 与渠道备注（2026-11-07）

迁移 0030 新建 `channel_keys`（现有 key 搬成第一把，`channels.api_key` 保留不删）、`channels.note`、`request_logs.channel_key_id / failed_key_ids`。网关按“灵枢 key + 会话编号”做最高随机权重哈希固定 key（`relay/keys.go`），`previous_response_id` 回原 key；`router.KeyHealth` 管单把 key 的冷却（429，按 Retry-After，最多 10 分钟）和失效（401 / 402 / 403，30 分钟后再试），5xx / 超时仍是渠道级、跳过同渠道其余 key；原 `router.Order` 由 `orderAttempts` 取代后删除。OpenCode 免费模型会话按 key 区分。管理端 key 列表（掩码、状态、24 小时次数、备注、启停），批量添加分追加 / 覆盖，服务端自动去重（覆盖时相同 key 沿用原记录），上限 50；冒烟测试可选 key；渠道备注显示在列表名称下方。测试：`TestKeyHealth`、`TestMultiKey*`（会话固定、429 本渠道换 key、401 标失效、5xx 跳过渠道、续接回原 key）、`TestChannelKeysSave`、`channels.browser.cjs`；测试环境加触发器把 `channels.api_key` 同步成一把 key。期间 WSL 重启清空 `/tmp`，未提交的改动丢失后重做，`AGENTS.md` 改为工作区放 `~/worktrees/`。

### 调用日志加峰值 RPM / TPM、响应时间中位数和快捷时间段（2026-11-07）

`store.requestLoad` 按调用日志的筛选算最忙那一分钟的请求数和 token 数、成功请求的首字和总耗时中位数，随汇总返回（`peak_rpm`、`peak_tpm` 及发生时间、`median_first_token_ms`、`median_total_ms`）。日志页汇总卡片 6 张（宽屏一行 6 张、中屏 3 张、手机 2 张，数字不折行），日期旁加今日 / 本周 / 本月 / 近 7 天 / 近 30 天。测试：`TestLogLoadMetrics`，`activity-logs.browser.cjs` 加新卡片和快捷时间段（含手机宽度不撑宽页面）。

### 服务分组失败重试次数与按原因重试（2026-11-07）

迁移 0031 给 `groups` 加 `retry_count`（0–4，默认 2，原行为不变；保存不带字段时保留原值，接口返回数据库里的实际值）。`relay.attemptAll` 改为按失败原因走：key 级失败换 key 不占次数（后面还有渠道时同渠道最多 10 把，最后一个渠道不限），渠道级失败占次数、换渠道或等 1 秒同渠道再试；所有 key 限流冷却时直接回 429 + Retry-After（`router.KeyHealth.MinCooldown`）。删除不再使用的 `router.MaxAttempts`。服务分组页加“失败重试”列和编辑项。用户指出最初“同渠道最多 2 把 key”的设计会坑免费 key 聚合渠道，改为上面的规则。测试：`TestLastChannelRotatesAllKeysThenRetryAfter`、`TestKeyRotationCapWhenOtherChannelExists`、`TestGroupRetryCountZero`、`TestSingleChannel5xxRetriesSameChannel`、`TestGroupRetryCount`、`models.browser.cjs`。

### 兑换码并入支付设置（2026-11-07）

系统设置去掉“兑换码”标签，兑换码收成一张卡片放在“支付设置”第二张（第一张为“在线支付”）；旧链接 `?tab=redeem` 落到支付设置并滚到兑换码卡片。开关“开放用户充值”改名“开放在线支付”并注明不影响兑换码；兑换码说明加“可以放到第三方发卡平台售卖（例如 wzyp.cn）”。只改前端和文档，无接口或数据库变更。测试：`redeem.browser.cjs`（合并后的两张卡片、旧链接、第三方平台说明，原有生成和兑换流程）。

### 分词固定偏移与 none 降档（2026-11-08）

- 超超 claude 检测 62 分词 5/12 判不通过，逐段看是 5 段一致、7 段恰好 +28：分词器一致，是部分请求被固定注入，属误报。对照所有分词不通过的记录，只有它是“0 和固定数”两种，其余（kinght、咔咔、codezhongzhuan、zoowyoo 等）零散不一致。新增 `fixedOffset`，这种情况记需关注。
- pikaqiu gpt 测 astra（检测 59）指纹 444 题全部 HTTP 400“Unsupported value: 'none'”，原重试条件只认报错里的 reasoning 字样，没重试；aresai gpt 测 astra（检测 60）上游把 Chat 转成 Responses，none 时回空流（对方后台显示 0 token）。改为两种都换 low 重试、按规则决定是否整次降档，指纹大部分降档时只作参考。测试：`TestTokensFixedOffsetIsInjection`、`TestProbeChatRetriesUnsupportedNone`、`TestProbeChatRetriesNoneOnEmptyStream`、`TestFingerprintLoweredEffortIsOnlyAdvisory`。
- 本轮复核四个 GPT 渠道：超超 gpt 100（未挂分组，没生效）；pikaqiu 100、93、79（一次会话像 luna，偶发混池）；aresai 93、79、86、93、93（指纹一直离官方 0.46–0.60，两次有会话像 terra）；code 86、86、86、93（指纹稳定是 sol，推理常 3/4）。aresai、pikaqiu 是官方 API 环境（基准 11 token），和 Codex 环境的官方样本有环境差，需要补官方 API 环境样本（渠道 16 OpenAI Platform）。

### 借鉴 ztest、cctest（2026-11-11）

用户用 key「检测抓取」让 ztest（Claude、GPT 各一轮）、cctest（Claude 三轮、GPT 两轮成功）测灵枢，抓包存 `references/probe-sites/`（原 `references/hvoy/` 改名）。cctest 判超超 gpt 疑似替换，用官方 Codex 重放其数字题证实超超 gpt 混了别的模型（详见 `research/model-probe.md`）。本次落地：`relay.CollapseDoubleV1`（`/v1/v1/…` 按 `/v1/…` 处理）；工具调用题工具名随机化；`probe.py` 加数字序列题（`--only numbers`，Claude 长回答 max_tokens 8192）。数字序列指纹用 6 个官方样本评估只认对 21/34，暂不接入检测，GPT 加采中。测试：`TestCollapseDoubleV1`、`TestToolNameIsRandom`，接口测试的模拟上游改为回传请求里的工具名。

### 检测请求伪装成真实客户端（2026-11-11）

本机假上游录下 Codex 0.160 的请求（7 条 input、77KB），cctest 抓包提供 Claude Code 2.1.281 的请求；`build_disguise.py` 生成去掉个人信息的伪装配置。新增 `relay.ProbeDisguise`（读取、填模型名和日期、生成 Codex turn 元数据）、`relay.ProbeResponses`（GPT 走 Responses），`ProbeMessages` 接入完整伪装，推理强度降档重试抽成 `effortFallback` 两边共用。本地对着假上游比对：请求头和真实客户端逐个一致，请求体字段一致。测试：`TestLoadProbeDisguise`、`TestProbeMessagesWithDisguise`、`TestProbeResponsesShapeAndParse`、`TestProbeResponsesFailures`。

上线（`a7f5997`）后实测：kirisame 快速档 86（推理 2/2 失败：Opus 调了 Bash 算题）、code gpt 完整档 71（推理 1/4：3 次调了 Codex 的 exec，custom_tool_call 没被识别成工具调用而成了空答案；指令层级回了“5”）。用官方 sol 在同样伪装下验证：原题也会调工具，加“不要用工具”后答对；只回某词 4/4 守住——code gpt 的指令层级问题是真的。随后修正（加不用工具提示、识别 custom_tool_call、伪装下注入只作参考）。

## 二、部署与发布证据（原 `docs/deploy.md`）

### 登录与注册页重新设计（2026-11-09）

原来是 antd 默认卡片，和首页视觉脱节。新增 `AuthShell`（北斗、远山、雾、左侧标题、右侧玉色面板）和 `auth.css`，`Login.tsx`、`Register.tsx` 只换外层，表单逻辑不变；页脚改为"还没有账号？创建账号""已有账号？去登录"，品牌标志链接回首页；按钮不再自动在两个汉字间插空格。字体子集加入 AuthShell 重新生成。`registration`、`auth-security`、`legal` 三个浏览器回归通过，桌面、手机、英文和浅色主题截图检查。

### 服务分组集合（2026-11-09）

迁移 0035：`groups.is_collection`、`collection_groups`。`store.ModelSource` 按模型找集合成员，网关用成员的渠道和倍率（重试次数仍按集合），`GroupModels`、`PricedModels` 展开成员；渠道不能挂集合，集合不能包含集合，类型创建后不改，操作日志快照带成员。前端：分组页“创建集合”、集合行标签和成员、编辑时选包含的分组；渠道页不列集合；key 和模型价格页对集合不显示倍率。测试：`TestCollectionRoutesByModel`（按模型选成员、排序优先、停用跳过、/v1/models 合集、日志分组名）、`TestCollectionSave`（成员规则、类型不变、集合不能挂渠道、用户端价格）、`models.browser.cjs` 集合部分。

### 转接兼容默认客户端与提示缓存（2026-11-10，PR #73）

审查 Codex 写的转接时，本地用假服务器抓到 Codex 0.160、Claude Code 2.1.322 默认配置的请求，发现两个方向都被拒：Codex 默认带 `web_search` 工具；Claude Code 默认带 `context_management`，并在 messages 里插 `role: system`。另外 Responses → Messages 完全没打缓存断点，Messages → Responses 没有 `prompt_cache_key`。修复后，重新抓到的 7 个真实请求逐个转换通过；`testdata` 放了两份去掉标识的样本，抓包脚本在 `scripts/capture-client-request.py`。删掉只在测试里用的 `bridge.Stream.ObserveBody`，整段 JSON 上游不再重复记用量。

线上验收（临时 key，用完即删，合计约 $0.002）：
- Claude Code 经转接调 gpt-6-luna（OpenAI Platform）：两轮都成功，第二轮输入 11957 token 里 9628 命中缓存，费用 $0.00144 → $0.00040。
- Codex 调 Claude：请求已转换并送达上游，但当时没有能完成调用的只有 Messages 地址的 Claude 渠道。kirisame 原生调用也返回 `OAuth refresh failed`，是号池授权过期；Anthropic Platform 余额不足。缓存断点留待有可用渠道时再实测。

### 调用设置与渠道亲和（2026-11-10，PR #74）

系统设置新增“调用设置”标签：调用限制从运营设置搬来；协议转接两个方向的应急开关（`bridge_responses_to_messages` / `bridge_messages_to_responses`，默认开）；渠道亲和说明；违禁词拦截占位。渠道亲和：同一优先级内按“灵枢 key + 会话编号”的最高随机权重哈希固定渠道（`store.Route` 加 `Priority`，`orderAttempts` 排序），取代原来同档随机。`ModelProtocols` 改为只返回原生协议，转接入口由网关按开关补上。测试：`TestChannelAffinity`、`TestBridgeSwitchOff`、`TestBridgeSwitches`、`calls.browser.cjs`；按新规则更新 `TestSamePriorityChannelsShareTraffic`。

### 上游卡死时换渠道（2026-11-11，PR #78、#79）

超超 gpt 连续 5 次 60 秒没回响应头，请求直接失败（attempts=1），Relay-gpt 后面三个渠道一个都没试：等响应头的时限和重试总时限都是 60 秒，第一次超时就耗光预算。#78 把重试总时限改为 2 分钟（`Handler.RetryBudget`），并新增 `request_logs.upstream_header_ms`（迁移 0037）；#79 应用户要求把流式等响应头的时限从 60 秒缩到 30 秒（发一句话也要干等 60 秒，体验太差）。近两周首字超过 30 秒的成功请求占 3.7%，是误判上限；上线后首半小时 47 条的响应头中位数 7.3 秒，说明多数中转要等首字才回响应头，30 秒的误判率接近这个上限，待复核。测试：`TestStreamHeaderTimeoutStillFailsOver`、`TestLogsUpstreamHeaderTime`。#79 合并时检测 67（超超 claude 完整档）还在跑，用户确认跑完（94 分）后才发布。

### 去掉使用模式（2026-11-11，PR #85）

用户决定不再区分自用 / 公司团队网关 / 商业中转，功能都是可开关的组件。删掉运营设置的“使用模式”卡片，`/api/admin/settings` 不再读写 `deployment_mode`（库里旧值保留，删数据的迁移会被发布流程当成破坏性迁移），删 `TestDeploymentModeIsCommercialRelay`；旧决策原文在本文件「被取代的决策」。

### 对话留存第一版（2026-11-11，PR #86；#91 修正）

迁移 0038：`conversation_blobs`（按 SHA-256 去重、gzip 的内容块）、`request_captures`（每次调用的骨架和回复）。入口套 `captureWriter` 记客户端收到的回复（8 MiB 截断，`Unwrap` 保留 Flush），结算后保存、失败不影响计费；`/api/admin/logs/{id}/conversation` 还原请求并抽出回复正文；全站日志请求详情分“详情 / 对话内容”。测试 `TestConversationCapture`（第二轮共享历史只新增 2 个块）、`TestReplyText`、`conversation.browser.cjs`。#91（Codex）改为按底层实际写出的字节记录，读取失败可重试，下载带 `response_truncated`。线上默认关闭。

### 设置页“运营设置”改名“主设置”（2026-11-11，PR #88）

重做 #84 里仍适用的部分（#84 的“商业中转运营”改名随 #85 作废，已关闭）。标签参数仍是 `operations`，旧链接可用。

### 项目额度（2026-11-11，PR #92 后端、#93 页面）

用户确认规则：创建人从自己余额转入、创建人审批、创建人管理、整个项目每周上限。迁移 0039（项目、成员、开放分组，`api_keys` / `request_logs` / `balance_adjustments` 加 `project_id`）。项目 key 从项目池预扣结算（池子可用和本周剩余取小，同样的行锁和单请求小额透支规则），开放分组在调用时再按创建人的权限校验。页面：「我的项目」（卡片、邀请码申请、项目弹窗：我的 key / 额度池 / 成员 / 规则）、用户编辑“允许创建项目”、主设置“项目”开关与全部项目列表（冻结）、API keys 页项目标签、操作日志项目标签。测试：`TestProjectFlow`、`TestProjectKeyChargesPool`、`TestProjectKeyRejections`、`TestProjectPoolHoldsUnderConcurrency`（5 个并发只放行 1 个）、操作日志覆盖登记、`projects.browser.cjs`、`users.browser.cjs` 补字段。

### 业务时区设置与项目额度周期（2026-11-12）

主设置加时区（`timezone`，默认 Asia/Shanghai）。`billing` 的规则时区改为可切换（`SetZone` / `ZoneName` / `ZoneLabel`，内置 `time/tzdata`），启动时读设置、保存后立即生效；项目每周重置的 SQL 按 `billing.ZoneName()` 算周一；`/api/me` 返回 `timezone`，前端写“北京时间”的地方改用设置的时区名。测试：`TestZoneSwitch`（时段、周末、描述随时区变化，非法时区拒绝且不改当前值）、`TestTimezoneSetting`、`calls.browser.cjs` 时区卡片。

同一 PR：项目额度周期由创建人选（按天 / 周 / 月）。迁移 0040 加 `period_limit`、`limit_period`（默认 week，旧 `weekly_limit` 值复制过去、旧列留着不用，方便发布失败时换回旧版本），接口字段 `period_limit` / `limit_period` / `period_spent`，网关提示写明“今天 / 本周 / 本月”和重置时间；规则页用分段选周期加金额。测试：`TestProjectKeyRejections` 补按月、按天的提示，`TestProjectFlow` 补周期读回和非法周期，`projects.browser.cjs` 补选按月保存。

### 中转面板模板与余额查询（2026-11-12）

用户问中转站能否查额度。用各渠道自己的 key 实测：sub2api 站 `/v1/usage` 直接给美元余额（超超 $9.07、阿瑞斯 $21.51、pikaqiu $0.08），new-api 站 `/api/usage/token/` 和 OpenAI 旧账单接口能算出余额（code gpt 约 $51.08、dongtoken 约 $1.21），超算互联网要网页登录，kirisame 当时返回“服务器更新中”。按用户建议新增渠道模板 `sub2api`、`new-api`（按根地址生成协议地址，同标准模板），余额查询接入两种面板；`relay.IsRootTemplate` 统一“根地址模板”判断，前端 `usesRootURL`。测试：`TestChannelBalanceQuery` 加 sub2api、新版 new-api（账户余额、单位反推）、老版 new-api（上限 − 已用）三例。

### 改为自动发布前的手动发布记录

2026-11-05 发布并复核（概览页改版）：DMIT 已发布提交 `b5090dcb1881e60bdaa1f28b8e368ea7192a0505`，运行中程序 SHA-256 为 `995c0f0635ac55fb8830db57aa06dd3b8cf036f2e012109afc7da837200e8f29`，属主 `lingshu:lingshu` 0755。发布前备份 `/var/backups/lingshu/lingshu-20261105T160124Z.dump`，SHA-256 为 `ab5105544efe475be997872e7e65a9e12e143fc319029ba90cb2e23b62080194`，`pg_restore --list` 可读（20 张表数据）。旧程序、配置与发布标记保留为 `prev-b5090dc`。只改前端，无迁移，schema 仍为 `0020_commercial_relay_mode`；回滚换回 `prev-b5090dc` 程序即可。内网与公网健康检查通过，公网入口资源 `index-DRFHDpk-.js` 与干净构建产物 SHA-256 `54ea3d0fd1851a35d5c296af7f8fc9f935b3e7b5abbec83227362855b7c184c0` 一致，服务日志无 ERROR。压缩成品上传约 9 分钟；部署方式拟改为 GitHub Actions 构建、DMIT 下载成品（仓库为公开仓库，下载无需 token），待确认。

2026-11-05 发布并复核（商业中转定位、用户筛选）：DMIT 已发布提交 `17e48474ff30321d33fe3d8661d424f53c85d149`（含 `5b70ebf` 用户启用状态筛选），运行中程序 SHA-256 为 `697774a77a95b8a17208223c80bc3d105e15686b2699f5ec1ac32b2f0c84d9ba`，属主 `lingshu:lingshu` 0755。发布前备份 `/var/backups/lingshu/lingshu-20261105T152552Z.dump`，SHA-256 为 `50be89fb5dcaabf842802ccc4cca7c86ea1ee047b57e3ae3928a90929a845355`，`pg_restore --list` 可读（20 张表数据）。旧程序、配置与发布标记保留为 `prev-17e4847`。

迁移 `0020_commercial_relay_mode` 后 schema 为 `0020_commercial_relay_mode`；线上 `deployment_mode` 原为未设置（按默认显示公司团队网关），现为 `commercial_relay`。回滚换回 `prev-17e4847` 程序即可，旧程序不认识该值时页面仍显示公司团队网关，不影响功能。内网与公网健康检查通过，公网入口资源 `index-CFF1fsTx.js` 与干净构建产物 SHA-256 `e45edd97b13e3e6af9008379b4b33b6cd758d7e0de872b8a7557d28351937ae2` 一致，服务日志无 ERROR。`5b70ebf` 单独上传的成品未安装，已删除，合并到本次一起发布，只重启一次。

2026-11-05 发布并复核（用户页与用户分组入口）：DMIT 已发布提交 `4b2736262197116eb4afb521b690888741b6d89e`，运行中程序 SHA-256 为 `a2afd6aaf36ffa6330facac0b55c88763cbe7d2fa751d6075b0209cd62ded542`，属主 `lingshu:lingshu` 0755。发布前备份 `/var/backups/lingshu/lingshu-20261105T145456Z.dump`，SHA-256 为 `e337e4a69775880f3cc991a5d8bfb05db26228a861aa1f9091cdd39525d7428d`，`pg_restore --list` 可读（20 张表数据）。旧程序、配置与发布标记保留为 `prev-4b27362`。无数据库迁移，schema 仍为 `0019_log_request_details`；回滚换回 `prev-4b27362` 程序即可。内网与公网健康检查通过，公网入口资源 `index-DkalBhoK.js` 与干净构建产物 SHA-256 `8b1556d50caca9e07ce5e9ffb46c46506dcab53f4dd30c9ffb1ed8d20d3baabf` 一致，服务日志无 ERROR。压缩成品约 5.3MB，上传约 7.5 分钟。

2026-11-05 发布并复核（请求 IP、请求列、速度口径）：DMIT 已发布提交 `88d8823f8fedf9a353e60acd693904664acb285e`（含 `6106589` 速度口径修正），运行中程序 SHA-256 为 `32388c364777dbd88580bf6ec62e8d01ed4e58a95d3b520b9474de6e1b974322`，属主 `lingshu:lingshu` 0755。发布前备份 `/var/backups/lingshu/lingshu-20261105T141959Z.dump`，SHA-256 为 `b01ab8a8427efb98a25a69a95b6361224c543ed5bca1a5f88f9a84d473f6b145`，`pg_restore --list` 可读（20 张表数据）。旧程序、配置与发布标记保留为 `prev-88d8823`。

迁移 `0019_log_request_details` 给 `request_logs` 加 `client_ip`、`reasoning_effort`，线上 schema 升到 `0019_log_request_details`。发布后第一条新请求记下公网 IP 与推理强度 `high`，确认 Caddy 经 Docker 网桥转发的 `X-Real-IP` 已被采信（此前全部记为 `172.18.0.4`，登录防护也按此计数）。公网入口资源 `index-CoclI6Bs.js` 与干净构建产物 SHA-256 `6b2bdabb4967d2da1322caff342c27b42b8c6bc584d2c19591087196e15d2d90` 一致，服务日志无 ERROR。0019 是纯增列迁移，回滚换回 `prev-88d8823` 程序即可。

传输备注：本次 WSL → DMIT 上行很慢，scp 13MB 成品中途断开过一次；改为本地 `gzip -9`（约 5.3MB）后上传，耗时约 16 分钟，服务器端解压后核对哈希一致。

2026-11-05 发布并复核（操作日志）：DMIT 已发布提交 `4ac5a7a56f887be66100e8b6c86262d2512166bc`，运行中程序 SHA-256 为 `e1541a729f2ac256267e7a44bbe838474008c4066f73e815c32e347d5c43ed86`，属主 `lingshu:lingshu` 0755。发布前备份 `/var/backups/lingshu/lingshu-20261105T104022Z.dump`，SHA-256 为 `b24c51029a7f7410cde04ed9e15d4e2f426cbf93ef5a9d00b7e9afaa583d006b`，`pg_restore --list` 可读（19 张表数据）。旧程序、配置与发布标记保留为 `prev-4ac5a7a`。

迁移 `0018_operation_logs` 新建操作日志表并回填历史余额流水，线上 schema 由 `0017_log_group_name` 升到 `0018_operation_logs`；10 条 `balance_adjustments` 全部回填，逐条核对无遗漏。服务启动、内网与公网健康检查通过，服务日志无 ERROR。公网入口资源 `index-YxoBAqJh.js` 与干净构建产物 SHA-256 `856a68a982db7fea5e48bf66d48c9cfd57148109849c34ce09c91df467d3a3db` 一致。上一版发布后的 72 条新请求均写入了分组名快照。

0018 只新建表并回填，旧程序不读该表：回滚只需换回 `prev-4ac5a7a` 程序。回滚后新产生的操作不会被记录，再次升级时表和已有记录保留。

2026-11-05 发布并复核：DMIT 已发布提交 `186bcc883cee3e4d073c9900deacf41ad65e8ae6`，运行中程序 SHA-256 为 `2c43284acb99cc22d694bef72fc8e451ce80a14cb81f80f7c57d33c6a939f81e`，属主保持 `lingshu:lingshu` 0755。发布前备份 `/var/backups/lingshu/lingshu-20261105T092701Z.dump`，SHA-256 为 `813a62c93e41922a54deddafbefc79176e8e431435732153d81ab48bdb7d6410`，`pg_restore --list` 可读（19 张表数据）。旧程序、配置与发布标记保留为 `prev-186bcc8`。

本次日志分为调用日志 / 操作日志两个标签：迁移 `0017_log_group_name` 给 `request_logs` 加服务分组名快照并按现有分组回填，线上 schema 由 `0016_user_note` 升到 `0017_log_group_name`。回填时 3185 条请求日志中 1190 条补上分组名；1995 条的 `group_id` 早已因分组删除置空（倍率快照 0.2、0.1、1 各有一批，2026-10-28 至 11-05），新迁移无法补回，可按 request_id 从删除前的每日备份恢复。旧进程等待进行中请求结束后退出，新进程启动、内网健康检查通过，服务日志无 ERROR。公网首页引用的 `index-B0Hsk727.js` 与干净构建产物 SHA-256 `4b0617cd224271183e28d25205035751f71f9894cc534714e8292f4c4d36a4fa` 一致。

0017 是纯增列迁移，旧程序不读该列：回滚只需换回 `prev-186bcc8` 程序，不需要数据库恢复。

运维备注：DMIT 的 SSH 对短时间内重复建连会直接断开（`Connection closed`），发布时用 `ControlMaster` 开一条主连接复用。本次从 WSL 直连 `gateway.piqode.com:443` 出现 TLS 握手失败（`SSL_ERROR_SYSCALL`），从 DMIT 经 Cloudflare 访问正常，公网核对改在 DMIT 上执行。

2026-11-01 发布并复核：DMIT 已发布提交 `a716f27161e93c0fca6c99fb2cce890ad43c0131`，运行中程序 SHA-256 为 `51becc46e164ec1614d46c6e72acb05b69d0593f1ffe3b627e1c780441b83f2e`，服务及内外网健康检查通过。发布前备份 `/var/backups/lingshu/lingshu-20261101T151309Z.dump`，SHA-256 为 `da3a5cfeda473da641ce9abe6a3bbf7bae21ed8f8b73cbb687d86b2b63ed17c7`，已通过 `pg_restore --list`。旧程序、配置与发布标记保留为 `prev-a716f27`。

本次新增管理员用户备注：迁移 `0016_user_note` 给 `users` 加 `note TEXT NOT NULL DEFAULT ''`，线上 schema 由 `0015_channel_balance` 升到 `0016_user_note`；该字段只在管理端用户列表返回，`/api/me` 不含。用户编辑弹窗同时把额度区的「备注」改名「额度备注」，并去掉「最近调整」列表（流水仍写库，可在账户日志与全站日志查看）。发布后用临时管理员会话只读核对：`/api/admin/users` 返回 `note` 字段、`/api/me` 不含该字段，会话已删除。公网首页与入口资源 `index-HpP6EULs.js` 的 SHA-256 为 `367755f967692605d101c7470865b5045b9210dec3a3001dcaace4e0ee230f74`，与干净构建产物逐字节一致。复核公网时注意：用 Python 默认 `Python-urllib` UA 访问首页会得到 403（Cloudflare），需换浏览器 UA。

0016 是纯增列迁移，旧程序不读该列：回滚只需换回 `prev-a716f27` 程序，不需要数据库恢复。

构建备注：本次 `npm ci` 因 registry 单包下载耗时过长（个别包 10–30 分钟）中断，改为复用已安装的 `web/node_modules`，并在复制前后校验 `package-lock.json` 与 `node_modules/.package-lock.json` 的 SHA-256 完全一致；构建仍取自干净的 detached worktree（提交 `a716f27`），worktree 除 `node_modules`、`web/dist` 外无改动。

2026-10-27 发布并复核：DMIT 已发布提交 `030f94751af51f2509d936f2ae51b0c250319698`，运行中程序 SHA-256 为 `493daa23191fcafd438c48493a1754c971898dd3d12b90f72b15be683e1efbe7`，服务及内外网健康检查通过。发布前备份 `/var/backups/lingshu/lingshu-20261027T155013Z.dump`，SHA-256 为 `f07af5f6a9aea19f561e994adf03ec529aa4ff87a59e7829fc82f8e3b46e26df`，已通过 `pg_restore --list`。旧程序、配置与发布标记保留为 `prev-030f947`。

本次取消上游余额估算，改为渠道「额度」按需查询：迁移 0015 删除 `upstream_accounts`、`upstream_account_entries` 两表及 `channels.upstream_account_id`、`request_logs.upstream_account_id`、`request_logs.upstream_cost`，渠道新增 `balance_detail` / `balance_checked_at` / `balance_error`。线上 schema 由 14 升到 `0015_channel_balance`，19 个渠道保留。用临时管理员在生产实测 DeepSeek、Moonshot、OpenRouter 三个渠道查询成功（¥8.93、¥71.345474、$9.97802656），无余额接口的智谱返回 400；验证账号与会话已删除。公网资源 `index-DhYQCzPW.js` 的 SHA-256 为 `cb18849d99b4cf4e728d0f97a2c324373d6790dd42d76251280970793950bf12`，与干净构建产物一致。

0015 是删表删字段的不可逆变更：旧程序依赖已删除的表和列，回滚不能只换程序，必须恢复发布前备份并接受备份之后的请求日志丢失；保留的 `prev-030f947` 只用于同一 schema 下的紧急替换。

2026-10-26 发布并复核：DMIT 已发布提交 `5f0ee4f475debb41d4e120f2e92cec32ea1dca81`，运行中程序 SHA-256 为 `d3e759a08f960cd6959f83187d868786a22dbe75c84225c92142cf2e8fc928d7`，服务及内外网健康检查通过。发布前备份 `/var/backups/lingshu/lingshu-20261026T234615Z.dump`，SHA-256 为 `dd22f00caa17cd4e5d94555528f5d75f5ba2ed7e68f80284055aa76515a98e92`，已通过 `pg_restore --list`。旧程序、配置与发布标记保留为 `prev-5f0ee4f`。前端资源 `index-Br285SK3.js` 的 SHA-256 为 `3cbe34a584e4dff178591701323cc0b22a691ad54bf7462edc77599c8d23fd9d`，与已推送提交的干净构建产物一致。

本次在用户和服务分组列表新增 ID 列，并将渠道列表表头统一为 `ID`。前端类型检查、前端及程序构建通过；登录后的三处页面已只读核对，用户及服务分组的显示 ID 与接口返回值一致，无接口或数据库变更。系统使用模式仍默认且仅开放“公司团队网关”。

2026-10-25 发布并复核：DMIT 应用正常，公网 `/healthz`、账户日志页与前端资源均返回 HTTP 200。应用版本为 `a08594cd18bbf66d6623d825952a0f6fab4d6e6a`，程序 SHA-256 为 `603c3d888ba62659bd4cd673c75d9a3ba0c68e30b5fcaf9ede4dcb0b2e2da696`，与 `/opt/lingshu/release.json` 一致。本次无数据库迁移。

该版本将模型调用、在线充值和额度调整统一纳入全站日志及用户账户日志，分页总数和各类金额独立统计。发布前备份为 `/var/backups/lingshu/lingshu-20261026T040328Z.dump`（UTC 时间），SHA-256 为 `8357fd0f9ec49cdf72cc98619ee8ad76dd2340511688fdc276f9fe7a25ddc311`，已通过 `pg_restore --list`；旧程序、配置及发布标记以 `prev-a08594c` 后缀留存。前端资源为 `index-D5w4AcIX.js`，公网内容 SHA-256 为 `08656f8a28bb9c1922f1c0fb3d516e342fd67d37acb21b49abc1d8b2d1b47d31`，与干净检出构建产物一致。

使用已有账号的短期验证会话，只读验证管理员全站日志与用户账户日志页面，以及全部、充值、额度调整和调用筛选，响应与页面均通过；验证会话已删除。未新增充值、未调整真实用户余额。

### DMIT 历史验收证据

#### 初次上线与恢复演练（2026-10-23）

初始数据库快照时间为 `2026-10-23T08:45:17.337778Z`，使用同一事务快照核对 15 张表：1 个用户、2 把 API key、11 个渠道、23 个模型、24 条渠道模型映射、43 条请求日志。随后从干净 worktree 发布 System One 提交 `4bef2a13d8bbd7ef654bb788aa2a26643ec74859`，程序 SHA-256 为 `f94184bf62c270543405752757025f91931b3c6d306d96d5fe026f05a66bdbfd`，当时为 schema 9。

- 公网 HTTPS、管理员登录、Secure / HttpOnly 会话 cookie、首页和构建资源通过。TypeSafe / Nace 模板可用，当轮没有自动创建对应生产渠道。
- 9 个启用渠道、12 个模型映射，三种聊天协议共 36/36 个真实流式测试通过，全部上报完整用量。公网 Chat 流式、Messages 和 Responses 非流式均 HTTP 200；Chat 样本含 259 个 SSE 事件及 `[DONE]`，首事件 0.415 秒、事件最大间隔 0.371 秒。
- 三笔调用总扣费 `0.0003729000 USD`，与 token × 价格 × 分组倍率、测试余额减少和 key 已用额度精确一致。验收账号已停用，会话撤销，测试 key 已停用；测试日志保留。
- 日常备份完成恢复演练，schema 9 的 15 张表逐表行数一致；验证库 `lingshu_restore_verify_20261023` 和 `lingshu_restore_release_4bef2a1` 曾保留供复核，2026-11-06 清理备份时删除。这是历史版本的恢复证据。
- 既有容器 ID、启动时间及重启计数保持不变，只对 Caddy 平滑 reload。数据库回环监听、应用网桥监听和三个服务 / timer 的开机启动验证通过。

DMIT 初始安装前备份和验收 JSON 保存在 root 私有目录 `/var/backups/lingshu-dmit-copy-20261023/`，包括原 Caddyfile、UFW 规则、既有数据库备份、快照 manifest、容器基线、协议计费与恢复演练结果。归档及数据库含密钥，保留在主机私有目录，不进入 Git。

#### 真实支付（2026-10-24 UTC）

多支付版本 `ba139c4b7b5df55fd8c81d39581b380bfd3bdbe2` 在 DMIT 完成 schema 13 迁移，原有用户、模型及余额调整流水完整保留。发布前备份为 `/var/backups/lingshu/lingshu-20261024T045936Z-pre-ba139c4.dump`，SHA-256 `80ff538eb4c01182b7bdff4919ce442b96398a9054536ccd3369bac193f87afc`；旧程序和标记为 `/opt/lingshu/lingshu.prev-ba139c4`、`/opt/lingshu/release.prev-ba139c4.json`。

使用现有管理员验收订单 `149dd1a4f9e707e1610e21d2317e3ca5`，报价 CNY 6.70、到账 USD 1，通知地址为 `https://gateway.piqode.com/api/payments/epay/1/prod/notify`。用户实际付款后，`2026-10-24T05:04:08Z` 收到有效成功通知并自动入账；独立向 ZPAY 查单确认成功、订单一致、实付 CNY 6.70。余额从 `$9.8493093969` 增至 `$10.8493093969`，仅一条 USD 1 流水，operator 为空；连续两次核对无重复入账。

付款后备份 `/var/backups/lingshu/lingshu-20261024T050524Z-post-epay-paid.dump`，SHA-256 `6e06cbae717fa3d0d02e323cc4c1778e1accb7f9f2881951205123178cd8ec1f`，通过 `pg_restore --list`。验收后通过管理接口开启 EPay 及充值总开关，配置版本为 2、通知版本为 1，钱包显示支付宝；这些是验收时的配置与余额，当前值以管理接口为准。Stripe、Creem、Waffo、Pancake 只有协议和 SDK 模拟测试记录，真实付款尚待验收。

#### DeepSeek 峰谷规则配置（2026-10-23）

DMIT 模型 ID 1 `deepseek-v4.1-flash` 在保留周末谷价的基础上补齐 UTC+8 18:00–09:00 和 12:00–14:00 两条谷价。通过管理接口保存，接口与数据库回读均为三条，`TestDeepSeekOffPeak` 边界测试通过。基础输入/输出/缓存读/缓存写价格为 0.30/1.20/0.006/0，谷价为 0.15/0.60/0.003/0（USD / 百万 token），按请求开始时间匹配，历史账单不追溯。

改前备份 `/var/backups/lingshu/lingshu-20261024T051740Z-pre-deepseek-time-rules.dump`，SHA-256 `1f9800dcf05cbb34570a69ed3df4dbee579eaa0c0e57607b1d282454211cf7e6`，通过 `pg_restore --list`；同前缀 `-model-before.json` / `-model-after.json` 保留修改记录。

#### 注册管理（2026-10-24）

`59d8759e87155ff453301db82572d3de67c5b592` 发布时完成 schema 14 迁移。发布前 DMIT 备份 `/var/backups/lingshu/lingshu-20261024T094052Z.dump`，SHA-256 `9c57620331c300caccb16cc9b9f07d6f3bc996f48fa800bfc7f62412f0460648`，通过 `pg_restore --list`；旧程序与标记为 `/opt/lingshu/lingshu.prev-59d8759`、`/opt/lingshu/release.prev-59d8759.json`。当次服务、内部及公网健康检查通过，公网注册状态为 `{"enabled":false}`，未生成注册码或新增账户。

## 三、被取代的决策（原 `docs/decisions.md`）

### 上游账户（2026-10-19，2026-10-27 已取消）

以下为历史决策，已被上方「上游余额查询」取代，保留供追溯。

用户提出估算各厂商账号余额，作为运维工具，和站内金额完全隔离。

- 余额记在"上游账户"上（你在厂商那里的账号）。2026-10-20 改为**并入渠道页**：一个渠道一把 key，对应唯一一个账户（同一账号开两把 key 没有意义，限流和余额都按账号算）。渠道列表有"余额"列，点开是余额面板（充值、校准、流水、设置）；删除渠道时余额估算和流水一起删。以后一个渠道支持多把 key 时，每把 key 各对应一个账户。
- 站内统一美元（用户决定）：录入和显示按当前用户的货币偏好换算，库里存 USD；充值、校准流水另存输入时的原始金额和币种。改系统汇率会让人民币账户显示的余额跟着变，下次校准纠正。
- 上游成本 = 站内基础价（不乘分组倍率）× 账户的成本系数，默认 1。以后有需要再加按模型单独设上游价。
- 上游成本按上游的计费方式记，和是否向用户收费无关：上游中途断流、没给 usage 但已经开始输出时，按估算算成本（用户不扣）。成本记在 `request_logs.upstream_cost`，同时扣账户估算余额。
- 校准：把估算余额改成真实余额，差额记为"偏差"，并显示距上次校准的估算花费。成本系数默认 1，也是调平系数：由人或 AI 看流水里的偏差手动调，不做自动建议（用户决定，别搞复杂）。
- 自动校准：DeepSeek（`/user/balance`，取 `total_balance`）、Kimi（`/v1/users/me/balance`，取 `available_balance`，含代金券）每小时用关联渠道的 key 查一次；`moonshot.cn` 记人民币，其他域名记美元。其他厂商只能手动校准。
- 提醒线目前只在页面标红；邮件等通知和"服务挂了提醒"一起做。

### 统一账户日志（2026-10-25 确认，2026-11-04 被「日志体系重构」取代）

> 调用与资金混在一张表的展示方式已废弃，以下仅作历史记录，现行规则见下一节。

- 全站日志与用户账户日志统一展示模型调用、已入账在线充值及人工额度调整；用户只能查看自己，钱包和用户编辑窗口的流水保留。
- 复用请求记录、余额流水和关联订单，在数据库合并排序分页，不新增日志副本或迁移。未传 type 的日志接口保持原请求查询行为。
- 消费、请求及 tokens 只统计调用，充值到账和额度净调整独立统计，分页总数不再使用请求数。充值详情只公开订单摘要，禁止返回支付配置和收银台数据。

### 部署使用模式的原始版本（2026-10-25，2026-11-05 已调整）

- 系统设置展示自用、公司团队网关、商业中转三种模式；现阶段仅允许选择公司团队网关。API 同样拒绝其他模式值，避免绕过界面限制。未配置时默认公司团队网关。

### 部署使用模式（2026-11-05 版，2026-11-11 被“核心加组件，不分模式”取代）

- 系统设置展示自用、公司团队网关、商业中转三种模式。现有功能（预付余额、在线充值、分组倍率计费、调用 / 操作日志）定位为「商业中转」模式，是第一个阶段性成果；当前只开放商业中转，「公司团队网关」标“开发中”，API 同样拒绝未开放的模式值。迁移 `0020_commercial_relay_mode` 把已有实例统一改为商业中转，未设置时默认商业中转。
- 公司团队网关的专用功能（预算、成本分摊、企业账号登录、原始内容留存等）待确认后另行设计。

### 充值订单单独成页（2026-11-06，同日被“充值并入操作日志”取代）

- 充值订单从「系统设置 → 支付设置」挪到「全站日志 → 充值订单」（仅管理员）：设置页只放设置。可按时间、用户、状态（待付款 / 已到账 / 失败 / 已过期）筛选。成功到账的订单同时出现在操作日志的“充值到账”；成员仍在「钱包充值」看自己的订单。

### MVP 范围与初始上游（2026-10-18）

**做**
- 网关：三个入口透传、key 鉴权、按优先级选渠道并重试、结算扣费、每次请求一条日志（用户、key、模型、渠道、token、金额、耗时、成败）。
- 管理端：用户（创建、角色、余额、用户分组成员）；用户分组（名称）；服务分组（倍率、启停、所有用户 / 指定用户分组、渠道归属）；模型（标准名 + 4 个价格）；渠道（模板、地址、key、协议、优先级、所属服务分组、拉取模型、名称映射、冒烟测试）；全站日志。
- 用户端：登录、余额、可用分组及其模型和价格、key 管理（名称、分组、限额）、自己的日志。

**初始 MVP 未做**：接入教程、统计图表（日志能筛选、能看汇总金额就够）、真实充值、注册、邮箱、人机验证、SSO、原始内容留存、跨协议转换、安全加固。

**初始 MVP 上游**：DeepSeek、Kimi、GLM、Qwen、Xiaomi MiMo、StepFun。后续上游扩展见下方记录。
- 模型（站内标准名 → 上游模型名）：`deepseek-v4.1-flash` → `deepseek-flash`；`GLM-5.3`；`GLM-5.3-FlashX`；`mimo-v2.6-pro`；`kimi-k3`；`kimi-k2.7-code`；`step-5-preview`；`qwen3.8-max`；`qwen3.8-flash`。没写箭头的，上游名和标准名相同。
- 2026-10-20 加入：`MiniMax-M3.1-Flash`（MiniMax 渠道）、`doubao-seed-2-1-pro` → `doubao-seed-2-1-pro-260915`（火山方舟渠道 volces）。豆包没有国际站价，按中国站价换算；缓存存储费（按小时）不计。`GLM-5.3-FlashX`、`kimi-k2.7-code` 于 2026-10-18 加入；kimi-k2.8 没有按量计费接口，不接。
- 2026-10-21 加入美国模型的站内价（官方价，USD / 每百万 token，输入 / 输出 / 缓存命中 / 缓存写入）：`claude-fable-5-1` 10 / 50 / 0.25 / 12.5；`claude-opus-5-5` 4 / 20 / 0.2 / 5；`claude-sonnet-5-5` 2 / 10 / 0.2 / 2.5；`gpt-6-astra` 10 / 50 / 1 / 12.5；`gpt-6-sol` 2 / 10 / 0.2 / 2.5；`gpt-6.1-sol` 2 / 10 / 0.1 / 2.5（原为 cctq 中转渠道填的 0.3 / 1 / 0 / 0.1，按用户要求改为官方价）；`gpt-6-luna` 0.1 / 0.5 / 0.01 / 0.125。来源：Anthropic 定价文档（Claude Code 内置资料，2026-10-06）与 OpenAI 模型页（用户委托查证）。DeepSeek 峰谷价（2026-10-23 调整）：工作日仅北京时间 09:00–12:00、14:00–18:00 为高峰价，其余时段与周末全天为低谷价，低谷为高峰价 5 折。按自然星期和时段计价。基础价 0.3 / 1.2 / 0.006 / 0 为高峰价，低谷价 0.15 / 0.6 / 0.003 / 0，由“仅周末”规则和两个低谷时段组成。阶梯价（2026-10-21 配好）：GPT 四款"输入超过 272K"整单输入和缓存 ×2、输出 ×1.5（gpt-6-sol 4 / 15 / 0.4 / 5，gpt-6.1-sol 4 / 15 / 0.2 / 5，gpt-6-astra 20 / 75 / 2 / 25，gpt-6-luna 0.2 / 0.75 / 0.02 / 0.25）；`claude-haiku-5-5` 基础 0.1 / 0.5 / 0.01 / 0.125，"输入超过 100K" 0.5 / 2.5 / 0.05 / 0.625。**推算值**：GPT 长上下文档的缓存写入（官方只给"未缓存输入价 × 1.25"的规则）、Haiku 5.5 的缓存命中和写入（按 Anthropic 通用的 0.1× / 1.25× 推算），官方页面没有直接印出这几个数。
- 2026-10-21 经 OpenRouter 接入（渠道 #12，优先级 -1）：Claude Fable 5.1 / Opus 5.5 / Sonnet 5.5 / Haiku 5.5、GPT-6 Sol / 6.1 Sol / Astra / Luna，以及新加的三个，2026-10-21 按厂商官方价（用户委托查证）：`gemini-4-argon` 2 / 10 / 0.1 / 0 为限时价，规则"2026-12-01 起"4 / 20 / 0.2 / 0（Google 官方：12-01 起翻倍）；`grok-4.7` 2 / 6 / 0.5 / 0，规则"输入 ≥ 200K"（填 input_above 199999）整单 4 / 12 / 1 / 0，上下文 500K；`muse-wonder`（官方 ID `muse-wonder-1.0`，OpenRouter 上是 `meta/muse-wonder`）4 / 20 / 0.2 / 0。三家都没有文档化的缓存写入费。gpt-6.1-sol 同时挂在 cctq（优先级 0）上，OpenRouter 作兜底。
- Kimi 账号目前处于 Moonshot 限流 Tier0（RPM 3、并发 1），多人同时用会 429；累计充值 ¥50 升到 Tier1（RPM 100）。用户决定不单独处理，随用量充值自然升档。2026-10-19 已升到 Tier1（并发 15、RPM 100）。

### 中转分组合并（2026-11-05 确认）

- `Relay-GPT`（倍率 0.2）分组下已无渠道：四个第三方中转渠道（dongtoken、kinght claude0.8、kinght gpt-94分、咔咔-gpt0.18）和自用 key 都已迁到 `Third-party Relay`，该分组随之删除。
- lsh 的 key「dddd」原本挂在 `Relay-GPT`，删除前迁到 `Third-party Relay`，沿用该组 1 倍率。原来 0.2 倍率的折扣随分组删除取消。
- 分组删除后，历史请求日志的 `group_id` 按外键规则置空，金额、倍率、模型等字段保留。

### 混元 Hy4 正式版定价（2026-11-05）

- 腾讯混元 Hy4 正式版（2026-11-04 发布）上线后与 preview 同价：中国站 ¥6 / ¥18 / 缓存命中 ¥0.3，按现行汇率 6.7 换算成站内价 $0.895522 / $2.686567 / $0.044776，缓存写入记 0。
- 正式版作为独立模型 `hy4` 加入，映射到 Hunyuan 渠道（同名映射上游模型 `hy4`）。`hy4-preview` 保留：上游 `/v1/models` 仍标 online，用户侧两个模型并存。


## 邮箱注册开发前的注册约定（被 2026-11-08 决策取代）

- 系统设置新增“注册管理”。注册开放程度默认“仅手动添加”；管理员可切换到“注册码注册”。“开放邮箱注册”作为未开放选项展示，前后端都不允许启用。
- 注册码由管理员批量生成，每批 1–100 个；每个注册码只能注册一个普通用户。注册码明文只在生成时返回，数据库只保存哈希；管理端可查看可用、已使用、已撤销状态并撤销未使用码。
- 开启注册码模式后，登录页显示注册入口。用户用注册码、用户名和至少 12 位密码注册，成功后自动登录并加入默认用户分组；注册码核销、创建用户、创建会话在同一事务完成。关闭该模式后拒绝自助注册，已有账号及注册码记录保留。
- 邮箱注册、邮箱验证和邮件发送不在本次实现范围内。
- 设置接口支持分别保存汇率或支付开关；旧客户端只提交汇率时保留支付开关状态。


## 邮箱注册与 Outlook 主备发信验收（2026-11-08）

- 独立工作区 `~/worktrees/lingshu-email-registration`、分支 `codex/email-registration`；新增迁移 `0032_email_registration`，旧用户邮箱保持空值，用户名密码登录不变。三种注册模式互斥，邮箱模式需要至少一个启用且授权检查通过的发件账号。
- Graph 按账号缓存 Access Token 并串行刷新，轮换 Refresh Token 写回数据库；缓存与写回均核对配置，旧授权检查结果不会覆盖新配置。按主备顺序发送；429 遵守 Retry-After，超时及结果不明不自动重发，202 只标记“已提交”。
- 验证码数据库原子抢占发送资格，随机 6 位、哈希保存、15 分钟有效、60 秒冷却、5 次错误上限；并发注册仅一次成功，用户创建、默认分组、审计和会话同事务。用户名冲突回滚后仍可使用验证码。
- 独立本地验收库通过管理接口导入私有文件第 3～7 个 Outlook 账号，一主四备；五个账号逐一授权检查、各向 `support@piqode.com` 发一封明确标注的测试邮件，Graph 全部返回 202，五个账号的已发送记录均核对通过。收件端验收独立于 Graph 接受结果。
- 受控 Outlook 收件箱真实收到验证码，完成普通用户注册、默认分组、自动登录及退出后的用户名密码登录；最终二进制重新检查五个账号授权通过。测试凭据已通过管理接口删除，测试用户停用，会话与验证码已清除，验证服务已停止；独立测试库和工作区保留复核现场，生产未改动。
- 浏览器回归覆盖邮箱发码/PoW/倒计时/自动进入控制台、注册码与手动模式、用户名密码登录、发信账号管理、授权状态门禁、凭据不回填，以及中文/英文 375px 手机布局；CI 已加入该回归。前端类型检查与构建通过，现有 bundle 大小提示仍在。
- 发布状态：分支开发验收完成，交付 PR 与 CI；由维护者决定合并，合并后沿用自动发布，生产账号导入和开放步骤见 `deploy.md`「邮箱注册与 Outlook 发信」。


## 开放注册与可选验证限制（2026-11-08）

- 用户调整需求：管理员手动添加保持原样；“开放注册”作为总开关，开启后显示“注册码验证”“邮箱认证”可选限制。无验证限制时仅填写用户名和密码；两项都选时需要同时满足，使用同一注册表单。
- 取代此前 manual / code / email 三种互斥注册方式。旧配置保留原有开放程度和验证要求，升级不自动扩大注册范围。
- 独立 PostgreSQL 库验证通过：总开关与限制配置、旧模式回退、无验证注册、单项注册回归、双项限制事务回滚、错误验证码计数、已关闭接口拒绝和无发信授权仍能关闭注册。全量 Go 测试中与改动无关包通过，修正审计字段新增后的断言后 API/store 新鲜全量通过；go vet 与格式检查通过。
- 关闭总开关保留验证条件偏好，再次开启时沿用原要求；发信账号失效时仍可关闭注册。无需新增 SQL 迁移，生产设置在本次 PR 合并前保持原状。
- 前端 TypeScript 与生产构建通过；浏览器回归覆盖关闭注册、四种验证组合、旧配置兼容、发信账号操作、用户名密码登录及中英文手机布局。现有构建包体积提示保留。按 neat-freak 核对现行决策、部署操作和文档链接，交付 PR，生产未变更。


## 旧版 PiQode 协议同步与注册同意（2026-11-08）

- 只读核对旧站 `options`：`legal.user_agreement` 为 4016 字符、`legal.privacy_policy` 为 1374 字符；原文取到项目外文件，未改写条款，不放入公开仓库。
- 新增公告下方两份协议的管理设置、公开阅读页及注册同意校验；生产原文导入在功能合并发布后通过管理接口进行，并核对内容一致。
- 新增迁移 `0033_legal_terms`，给用户添加可空同意版本与时间字段；独立 PostgreSQL 全量 Go 测试、go vet、格式与差异检查通过。原文保存不修改空白，公开读取与保存内容一致；缺少同意或版本过期在核销注册码/验证码前拒绝。
- 前端类型检查与构建通过，全部 9 项浏览器回归通过；包含必选勾选框、链接保留注册输入、协议读取失败及重试、原文纯文本渲染、后台分别保存、中英文和手机布局。后端空白判定与前端一致，保存原文不 trim；文档链接与规则一致性检查完成。


## 2026-11-08：协议范围更新

原有“MVP 只做同协议透传、跨协议以后处理”的决策由 Responses → Messages 方案取代。原生入口继续保留；本期只新增 Responses 客户端到 Messages 上游，按现有渠道顺序自动选择，其他方向单独规划。实施和验收在 codex/responses-messages 独立工作区完成，PR 待用户决定合并。


## 2026-11-08：Responses → Messages、显式压缩和客户端 WebSocket

- 分支 `codex/responses-messages` 基于 `102e740`，独立 worktree；增加直接转换器、按上游协议路由与原始 Messages 用量结算、显式摘要和自包含回灌、连接内 WS 续接。模型/渠道标明 Responses（转接），日志增加上游协议、用途和转换诊断。
- 新增迁移 `0034_log_upstream_protocol.sql`，只添加日志字段、按旧 protocol 回填 upstream_protocol；用户余额、定价和生产渠道配置不变。
- Codex CLI 0.160.0 在本机隔离库、固定渠道 23 完成 HTTP/WS 的真实 exec_command、custom apply_patch、读回及二次修改；手动和低阈值自动摘要后恢复随机标记与文件阶段；OpenAI 名称分支的 compaction_trigger、legacy compact JSON 回灌、签名思考回灌、取消、重连和失效引用后完整重发通过。完整证据和字段语义见 [转接验收](research/responses-messages.md)。
- 最终真实验收隔离账本 110 条：105 success、2 cancelled、2 upstream_error、1 rejected；成本 $1.4786164，按四桶单价重算差异 0。加前期压缩实验约 $0.057872，累计约 $1.5365；预算 USD 10。两条取消使用现行估算规则，失败不扣费。真实 Codex turn/interrupt 返回 interrupted；显式 response.cancel 返回 cancelled。
- 全量独立 PostgreSQL 测试、go vet、前端构建、10 个浏览器脚本通过；转接/WS 纯测试另有 race 检查。Vite 单包超 1600 kB 的体积提示保留，构建成功。原生 Chat/Messages/Responses/System One 回归保持通过。
- 交付状态：PR 待合并；生产未部署。规则与协议说明已对齐，记忆只读；独立 worktree 和验收现场保留供复核。

## 2026-11-08：四处后台列表点击行编辑

- 渠道、模型定价、用户和服务分组列表移除行内“编辑”按钮，点击行内非操作区域打开原有编辑窗口；可编辑行显示指针并支持 Enter / Space。
- 行内测试、删除、启停、额度查看和拖拽各自独立，弹出层事件与文本选择不连带打开编辑。普通管理员仍不能编辑超级管理员账号。
- 前端类型检查和构建通过；channels / models / users 三个浏览器脚本通过，覆盖按钮消失、行点击、键盘、删除取消、启停、真实拖拽排序、用户权限、中英文及手机布局。现有 Vite 包体积提示保留。
- 基于 main `102e740` 的独立分支 `codex/row-click-edit`，不包含协议转接 PR #58；交付 PR，生产未发布，工作区保留供复核。

## 2026-11-08：Agent 配置提示词更新

- 概览页“Agent 配置”替换为用户提供的英文提示词：先获取模型并自动选择最低价适用模型做小额测试，失败输出脱敏错误、诊断和网站检查项并等待修复；成功后询问目标 Agent、备份和修改用户级配置，说明重载方式并汇总。配套介绍同步为先测试再配置，地址仍按当前部署设置填入，复制按钮复用同一提示词内容。
- 前端类型检查、生产构建与 overview 浏览器回归通过，检查新提示词、部署地址、步骤顺序、工具列表、密钥占位和手机宽度；既有 Vite 包体积提示保留。初次本地回归因复用其他 worktree 的依赖未完成页面加载，改为本工作区独立安装锁定依赖后通过，依赖清单未变。
- 按 neat-freak 核对受影响文档与实现；基于 main `8d0a876` 的独立分支 `codex/agent-setup-prompt`，交付 PR，生产配置不变，复核工作区保留。

## 2026-11-08：用户分组、启停开关与日志刷新

- 用户列表“可用服务分组”改为“用户分组”，显示真实所属用户分组标签，无分组显示“无”；可用服务分组继续在编辑窗口预览。“状态”标签改为“开关”，仅提交 enabled，停用需确认，请求中按行显示加载状态，失败保留原值，保留自己与超级管理员账号的权限保护。
- 渠道列表“协议”表头改为“原生协议”；调用日志“全部状态”右侧新增刷新按钮，复用原加载流程刷新列表和统计，保留筛选与页码。全站日志与账户日志共用这一交互。
- 前端类型检查与构建通过；users、channels、activity-logs 三项浏览器回归通过，覆盖用户分组与服务分组区分、启停及确认取消、失败状态、按行加载、权限、点击开关不打开编辑、中英文、手机布局，以及刷新请求保持模型、状态、日期与页码。既有 Vite 包体积提示保留。
- 按 neat-freak 核对受影响决策与代码；基于 main `8d0a876` 的独立分支 `codex/user-list-controls`，只交付 PR，生产保持现状，复核工作区保留。此前四处点击行编辑已通过 PR #59 发布为 `8d0a876` 并完成线上验收。

## 2026-11-08：模型检测并发上限调整

- 按用户要求，全站同时运行的模型检测任务上限由 2 个调整为 5 个；达到上限仍拒绝新任务，现有任务执行方式不变。
- 同步现行决策与计划状态；`git diff --check`、`go test ./internal/probe ./internal/api` 通过，待 PR 合并发布。

## 2026-11-09：首轮安全加固（PR #63，未发布）

- 独立工作区 `~/worktrees/lingshu-security-first`、分支 `codex/security-first`，基于 main `7cb680f`。登录与 challenge 分别使用每 IP 30 次/分钟、突发 10 的令牌桶，在查询数据库与 bcrypt 前拦截；429 包含 Retry-After 和等待提示。闲置 IP 桶和已消费 PoW 按期清理，现有失败锁定保留。
- 登录、注册、发码、登出和会话写接口检查 Origin / Referer / Fetch Metadata，带请求体时要求 JSON；无来源头 CLI、无体动作、模型 API 和支付通知保持原有使用方式。登出 Cookie 补齐 Secure 和 SameSite=Lax。
- Caddy 模板仅处理 gateway 站点：remote_ip 放行 Cloudflare 官方 IPv4 15 条、IPv6 7 条（2026-11-09 核对），直连与伪造转发头拒绝；添加五项安全头及旧站扫描路径规则，保留 SSE 和 WS。官方 v2.11.9 源码确认活动 HTTP-01 挑战在用户路由前处理，TLS-ALPN 位于握手层；真实证书续期留待获准发布时核对。
- 本地专用 PostgreSQL 库全量 `go test -count=1 -p 1 ./...`、`go vet ./...` 和相关 race 测试通过；覆盖限流、冷却恢复、独立 IP、清理、来源校验、登录、注册、后台操作与支付。首次共用测试库遇到并行重建 schema，改用本任务独占库后通过。
- 前端类型检查与生产构建、登录限流提示、注册、用户、协议浏览器回归通过；新增回归确认 429 提示显示后不密集重试。现有 Vite 包体积提示保留。应用提交 `c6d732c` 的 CI Go / 前端及全部浏览器回归通过。
- `python3 scripts/test-caddy-security.py` 使用固定 `caddy:2.11.9-alpine` 与本地模拟上游通过：模板 validate、真实连接来源允许/拒绝、伪造头拒绝、X-Real-IP 覆盖、安全头、扫描路径、HTTP 308、SSE 即时首事件、WS 101 及数据帧；已加入独立 CI job。不消耗真实模型额度。
- 按 neat-freak 核对 decisions、plan、deploy 与实现；初始 PR #63 单独交付，应用未发布、现役 Caddy 未修改；Caddy 的备份、候选校验、原位更新、平滑 reload、低频检查及回退步骤见 deploy。工作区和独立测试库保留复核，未修改规则或用户记忆。

- 后续用户授权处理全部未合并 PR：#62 已合并，#58 与 #63 分别完成集成检查后合并发布，保留各自验收证据。


## 2026-11-09：三个 PR 合并发布与转接产物复验

- PR #62（模型检测并发 5）、#58（Responses → Messages 转接）、#63（首轮安全加固）合并到 main。应用 `eba864f` 于 2026-11-08T18:02:18Z（北京时间 11-09 02:02）自动发布，程序 SHA256 `50b0bc0c15487fa3ca0689bf77132b9989aafc8ee859d81e51dc062c39413532`，数据库 schema 到 `0034_log_upstream_protocol`，发布前备份 `lingshu-deploy-20261108T180158Z-eba864f.dump`。
- Caddy 站点防护单独发布于 2026-11-08T18:13:39Z（北京时间 11-09 02:13），生产配置 SHA256 `fbc78bd7580f2cb7bc22d69441986962f604c1830cb695e20ae3d1a62ca57b4a`，备份 `/opt/newapi/Caddyfile.pre-lingshu-security-20261108T180518Z`。首次发布脚本用 urllib 默认 UA 被 Cloudflare 1010 拒绝并自动回滚，改用 Lingshu-release-check UA 后发布成功，未改 Cloudflare。旧站、公开 health 与内部 health 均 200；cancel 语义按源码与 mock 在生产 Caddy 2.11.4 确认通过，`flush_interval -1` 未改。
- #58 合并前后共解决 4 处冲突：渠道列表保留 main 的“原生协议”表头并保留转接标记，CI 配置保留 auth-security 浏览器回归与 Caddy 隔离防护 job 并加入转接回归；CI 的 Go 测试、前端与浏览器回归、Caddy 隔离防护三项全绿。
- 发布产物最小真实复验（隔离库 `lingshu_bridge_acceptance`、渠道 23 隔离上游，非生产路由）：用与线上一致的二进制哈希复跑 HTTP 最小文本和同一个 WS 连接内的预热、生成、续接。三条成功请求的日志均为 `protocol=responses`、`upstream_protocol=messages`、`operation=generation`，四桶合计 input 2040、cache_read 0、cache_write 0、output 83，逐条按四桶重算与 cost 列不一致条数为 0；隔离账本由 $1.4786164 增至 $1.4884364，实际花费 $0.00982。另有 1 条请求被上游内容策略拒绝，0 token、0 扣费。WS 预热不计费也不留调用日志。
- 最终低频线上检查：公开 health 与登录页 200、匿名管理接口 401；跨域、null origin、其他子域和 cross-site 请求 403，表单请求 415，同源与无来源 CLI 的损坏 JSON 400（到达解析器，未实际登录）；`/v1/responses` 带恶意 Origin 但无 key 返回 401，仍走独立鉴权。外部 curl `--noproxy '*' --resolve` 到源站 IP 为 403，附加 X-Forwarded-For、X-Real-IP、CF-Connecting-IP 伪造 Cloudflare 来源仍 403；`/.env`、`/.git/config`、`/wp-login.php`、`/actuator/health` 路径 404，HTTP 308，五项安全头取值与模板一致。运行中的二进制 SHA 与清单一致（`50b0bc0c…`），eba864f 发布前 dump 校验通过，四个服务与 timer 均 active，Caddy 配置 SHA `fbc78bd7…`，旧站 200，SSH 正常。
- 保留的既有提示：Caddy 模板校验通过但仍有一条格式 warn（Caddyfile 未按 `caddy fmt` 排版），未额外格式化配置；既有的 Vite 单包超 1600 kB 体积提示保持不变。
- 生产路由的真实模型调用未在本轮验收，本轮只做入口与鉴权的低频检查。


## 2026-11-09：渠道协议列表头与转接标签弱化

- 用户调整：渠道列表的“原生协议”列改回“协议”，转接的 Responses 保留但显示更浅。列头改为「协议 / Protocols」，只有 Messages 地址的渠道继续标出「Responses（转接）」，去掉 cyan 强调色，改为浅底细边加三级文字色（跟随明暗主题）；模型页和调用日志的转接说明不变，网关行为不变。
- 浏览器回归同步：渠道列表断言列头为「协议」、转接标签存在、标签文字色等于三级文字色且不同于原生协议标签；英文界面断言列头 Protocols 与 Responses (bridged)；浅色主题下复验同一颜色规则。
- 基于 main `7a07de7` 的独立分支 `codex/channel-protocol-label`，交付 PR 待合并；生产未改动。

- 验证：npm run build、bridge.browser.cjs（中文/英文、深色/浅色）和 channels.browser.cjs 均通过；保留既有 Vite 单包体积提示。

## 2026-11-09：引用内容下载超时换渠道

- 线上错误样本：HTTP 400、`invalid_request_error`，消息为 `Upstream could not download the referenced content before its timeout. Check the URL's reachability and lifetime.`；此前单次仅尝试一个渠道。
- 定向识别该错误，复用渠道重试、失败累计、冷却及日志；保留原始 HTTP 状态与错误，其他参数错误仍直接返回。
- 验收：新增错误分类、换渠道与连续三次失败冷却回归；使用独立数据库 `lingshu_download_failover_test`，`go test -count=1 ./internal/relay ./internal/router`、`go vet ./internal/relay ./internal/router` 与差异检查均通过；现有普通 400、首事件故障、输出后不重试及结算回归一并通过。交付 PR，待合并发布。

## 2026-11-09：引用内容下载超时修复发布

- PR #67 审阅后 squash 合并为 `22e1f6060a6661c989b5237e4cc6620443471123`；PR CI、main CI `42554211489` 和 Release `42554408944` 均通过。2026-11-09 11:06:56（Asia/Shanghai）DMIT 自动发布完成。
- 运行二进制 SHA-256 与 release.json 一致：`9882bf80a7edbbade7a5c383b0bd2ff07548834f1b01631be40d7caca112e85d`；备份 `lingshu-deploy-20261109T030625Z-22e1f60.dump` 校验通过、25 张表数据，schema 仍为 `0034_log_upstream_protocol`。应用、数据库、发布与备份 timer active，内部与公开 healthz 均 200。

## 2026-11-09：Messages → Responses 反向转接

- 独立分支 `codex/messages-responses`，直接请求/响应转换，复用路由、限流、日志与结算；渠道原生 Messages 地址优先。模型能力补充 Messages 转接入口，渠道反向标签与 #66 的淡色语义一致。
- 新包 `internal/relay/messagesbridge`：按消息顺序转换文本/图片/文档、函数声明/调用/结果、thinking 封装回放；命名恢复、参数对象和配对校验；明确报出未支持的服务端工具、引用注解及专用语义字段。思考加密条目仅取最终完整状态，并固定回放来源渠道/key。
- 模拟上游与独立 PostgreSQL `lingshu_reverse_root` 覆盖 HTTP 流式/JSON、非流式聚合、原生优先、首事件重试、断流不收费、取消、错误脱敏、Responses 原始缓存用量和一次结算；包测试覆盖并行工具、转义/Unicode、思考回放、终态与畸形事件。前端模型/渠道桥接标签与既有日志浏览器回归通过。
- 未使用生产数据或真实付费模型，没有真实 Claude Code 端到端验收；本次交付 PR，不合并发布。已有 Vite 包体积提示保留。研究来源、映射规则与限制见 `research/messages-responses.md`。

- 最终复核：go vet ./...、隔离库 go test -count=1 -p 1 ./...、前端构建、bridge.browser.cjs 与 channels.browser.cjs 通过；补充历史 assistant 文本/工具顺序、文档引用拒绝和显式 effort 优先回归。#66 与最新 main 的冲突已解决且新一轮 CI 全绿，本分支基于 #66 组织独立增量 PR。委派独立审阅遇到 429，后续由主代理复核，未记录为独立审阅通过。
## 2026-11-09：协议标签与反向转接发布

- 用户授权处理全部待合并 PR：#66 squash 为 `302cf7e154eb0e65f7ec7ea83ca3c6d02b60a890`，北京时间 11:59:45 上线；#68 同步 main 并解决冲突后重新通过 Go、前端与浏览器、Caddy 三项 CI（42560288019），squash 为 `d379ef25a41765b8ee49329748de87ec22788588`。
- main CI 42560569112、Release 42560809176 通过；2026-11-09 12:17:24（Asia/Shanghai）DMIT 发布 d379ef2。程序实际 SHA-256 与 release marker 一致：`a93a67c4e9ac6a16665580b3ab7e0cc6bc3c9bf9f29a757c64c73da79ac44898`。
- 发布前备份 `lingshu-deploy-20261109T041659Z-d379ef2.dump` 校验 OK，部署检查 25 张表数据；schema 保持 `0034_log_upstream_protocol`。应用、数据库、发布及备份 timer active；内部与公开 healthz 为 200，匿名管理接口为 401。
- Messages → Responses 的真实 Claude Code 与付费上游端到端仍待验收；本轮未增加模型支出。按 neat-freak 同步现行决策、计划状态、研究记录与发布事实；本轮未修改 Caddy、规则或用户记忆，工作区和测试库保留复核。


## 2026-11-09：兑换码独立开关

- 「系统设置 → 支付设置 → 兑换码」新增“开启兑换码”，默认开启并沿用现有 settings 表，切换立即保存，独立于在线支付开关；缺少设置的已有部署继续可兑换，无数据库迁移。
- 关闭后进入或刷新钱包隐藏兑换码卡片，余额、在线充值与充值记录保留；后端直接兑换返回 403，不核销、不入账、不累计猜码失败。管理员仍可生成、查看、撤销兑换码；重新开启后有效码恢复兑换。开关修改进入操作日志，保存其他设置不覆盖它，保存失败保留界面原状态。
- 验收：独立 PostgreSQL 容器 `lingshu-redeem-toggle-test`（本地端口 25439，数据库 `lingshu_redeem_test`）上 `go vet ./...` 与 `go test -count=1 -p 1 ./...` 全通过；新增接口回归覆盖默认开启、权限、两个开关组合、局部保存、关闭不消费及重新开启只兑一次。`npm run build` 与扩展的 `redeem.browser.cjs` 通过，覆盖开关保存/刷新/失败、关闭钱包入口、保留其他卡片、关闭时生成以及重新开启兑换。保留既有 Vite 单包体积提示。
- 按 neat-freak 同步 decisions、payments 与 plan 钱包状态，代码和文档合同一致；使用独立 worktree `~/worktrees/lingshu-redeem-toggle`、分支 `codex/redeem-toggle` 交付 PR，待合并发布。共享主仓库原有内容保留，未操作线上；规则和用户记忆无需变更，worktree 与测试库保留复核。


## 2026-11-11：API key 可选过期时间

- 创建和编辑 API key 增加日期与时刻选择，按浏览器本地时间显示，以带时区时间戳提交；留空为永不过期，可清除或延长，列表展示过期时刻与已过期标签。新增迁移 `0036_api_key_expiration`，只增加可空 `expires_at`，已有 key 继续永不过期。CLI 创建 key 保持原默认行为。
- 四个调用入口、模型列表、余额查询和 Responses WebSocket 升级复用同一鉴权；过期返回 401，在请求上游和预扣前拒绝，不扣费、不写调用日志。已接收的请求照常处理。新设的时间必须晚于现在；局部更新省略字段保留原值，显式 null 清空；已过期 key 可原样保留时间并修改资料，浏览器毫秒往返保留数据库原微秒精度。有效期修改沿用同事务操作日志，前端按本地时间展示。
- 验收：独立测试库 `lingshu_key_expiration_test` 上全量 `go test -count=1 -p 1 ./...` 与 `go vet ./...` 通过；新增接口和网关回归覆盖创建 / 更新 / 清空 / 非法时间 / 所有权 / 操作日志、四协议拒绝、余额不变、请求间过期识别及 WebSocket 握手拒绝。`npm run build`（含类型检查）、`npm test`、`keys.browser.cjs` 和既有 `activity-logs.browser.cjs` 通过；浏览器覆盖默认永不过期、本地时间转换、编辑回填与清空、已过期 key 改名、过去时刻校验和新建表单重置，深色编辑窗口已截图核对。保留 Vite 既有单包体积提示。
- 按 neat-freak 核对代码、决策、计划字段和 CI 浏览器入口；规则无须变更，用户记忆只读。分支 `codex/api-key-expiration` 交付 PR，待合并发布；本轮未操作线上，独立 worktree 和测试库保留复核。

## 2026-11-11：用户编辑抽屉与 API key 点击行编辑

- 编辑用户沿用渠道页右侧抽屉，桌面宽 720 px、窄屏占满可用宽度；取消与提交固定在顶部，表单内容独立滚动。资料、角色、账号状态与额度仍一次提交，保留原有权限、停用确认和保存失败草稿行为；创建用户仍使用原弹窗。
- API keys 移除行内“编辑”，复用现有 `rowEditing`，点击行的非操作区域或键盘 Enter / Space 打开编辑；开关、删除确认和取消、文字选择保持各自行为。
- 验收：`npm run build`（含类型检查）、`npm test`、`users.browser.cjs` 和 `keys.browser.cjs` 通过；新增桌面右侧定位、滚动时顶部按钮固定、390 px 窄屏布局、行键盘操作、文字选择及开关 / 删除隔离回归。既有用户权限、保存失败与取消、额度提交、API key 有效期回归全部通过；桌面、手机及深色 API key 编辑截图已核对。保留既有 Vite 单包体积提示。
- 按 neat-freak 核对 decisions、plan、实现和 CI 浏览器入口；改动仅涉及这两处交互、相关回归和文档，补入现有 PR #76，待合并发布。未操作线上，工作区保留复核。


## 2026-11-11：API key 有效期与编辑交互发布

- 用户授权合并发布 PR #76，squash 为 `7f66ca29928b223713ef13a24c2d3f8ac7e5a3d1`；main CI `42865921936` 的 Go 全量测试、前端与浏览器回归、Caddy 隔离回归全部通过，Release `42866481555` 成功。DMIT 于 2026-11-10T17:39:19Z（Asia/Shanghai 11 月 11 日 01:39:19）完成发布。
- `/opt/lingshu/release.json` 的提交与发布目标一致，运行程序 SHA-256 与 GitHub 清单均为 `07371cfd66e83fd33cfffa02daf8ce3b0f71bb92596688bb371737c1658c4eaf`。迁移已到 `0036_api_key_expiration`，`expires_at` 为可空 `timestamp with time zone`；当次核对原有 6 把 key 均未设置有效期。
- 发布前备份 `lingshu-deploy-20261110T173856Z-7f66ca2.dump` 的 SHA-256 校验通过，`pg_restore --list` 可读且包含 26 张表数据。应用、数据库、发布 timer 和备份 timer 均 active，PostgreSQL 就绪；内部和公开 `/healthz` 为 200，用户与 API keys 页均 200，匿名管理接口 401。
- 公网两个页面均加载 `/assets/index-B-fNZ40d.js`（SHA-256 `a29d8d511bb38e833170f8be948487df5b994dc77542b1ce84df9df5616ecd36`）和配套 CSS。对公网站点提供的前端成品重跑用户编辑与 API key 浏览器回归，通过右侧抽屉、顶部固定按钮、390 px 手机布局、权限与提交保护、行点击 / 键盘编辑、开关 / 删除 / 文字选择隔离和有效期往返；API 请求由测试夹具拦截，未用这些交互改写生产数据，未发起付费模型调用。公网手机截图已复核。
- 按 neat-freak 核对代码、发布清单、运行状态与现行规则，更新 plan 当前状态；规则无须调整，用户记忆只读。保留工作区、测试库和截图供复核；本次未进行清场，既有 Vite 单包体积提示保留。

## 2026-11-11：模型映射自动识别

- 渠道拉取或手动填写上游模型名时，按完整名、去掉一层厂商前缀后的同名、数字版本点号 / 连字符依次查找，忽略大小写和首尾空白；仅唯一候选自动选中。`openai/gpt-6.1-terra` 对应 `gpt-6.1-terra`，`anthropic/claude-fable-5.2` 对应 `claude-fable-5-2`；手动选择保留，上游名不改，不自动创建模型和价格。
- 验收：前端类型检查与构建、`channels.browser.cjs` 通过；覆盖手动粘贴、完整名优先、去前缀后的同名优先、版本号匹配、多候选留空、不同型号不匹配、保留手动选择、拉取列表“站内已有”提示、添加后的自动映射及保存请求。既有 key 管理、行操作和拖拽回归通过，保留 Vite 既有单包体积提示。
- 按 neat-freak 对齐 decisions、plan、界面说明与回归，改动限于渠道模型映射；无需迁移或规则变更。独立 worktree `~/worktrees/lingshu-model-mapping`、分支 `codex/model-mapping-autodetect` 交付 PR，待合并发布，线上配置不变。


## 2026-11-11 对话留存准确性与读取反馈修复

- 修正响应记录器：先转发，再按底层返回字节数留存，短写和零字节失败不再记入未成功写出的内容；8 MiB 上限与流式 Flush 保持。
- 请求详情的对话读取失败显示错误和原位重试，切换详情时旧请求结果仍由 effect 清理隔离；下载 JSON 携带 `response_truncated`，便于后续分析识别残缺回复。
- 决策与记录器注释注明 WebSocket 保存展开后的 HTTP 请求体及转帧前 SSE；原始帧与之后补发终态另属 WS 层。
- 验证：短写/零字节/正常写、8 MiB 截断与 Flush 单元回归、隔离数据库完整 relay 包测试、`TestReplyText`、Go vet、前端类型检查与构建通过；对话浏览器回归覆盖 HTTP 500 后重试恢复、完整/截断下载标志，日志页浏览器回归通过。本次交付 PR，发布以合并后验证为准。


## 2026-11-16 Qwen4 Max 官方渠道上线

- 模型 `qwen4-max`（ID 44），追加到既有 Qwen 渠道 ID 6，保留渠道原有模型、Key、协议地址与分组，适用于 Official API 分组。通过管理接口创建模型与更新映射，操作日志保留；无需应用发布。
- 官方定价来源：[QwenCloud Qwen4-Max](https://www.qwencloud.com/models/qwen4-max?region=ap-southeast-1)。USD / 百万 token：输入 1.5、输出 4.5、缓存读 0.075、5 分钟显式缓存写 1.875；1 小时缓存写为 3，当前模型四价配置采用既有的 5 分钟口径。未添加价格规则和 Fast 倍率。
- 正式型号已可用。`qwen4-max-preview` 的预览期与 Token Plan 限制属于另一型号；普通百炼 `/models` 当时尚未列出正式型号，但直连正式型号 HTTP 200，答案与 usage 正常。
- 线上变更前备份 `/var/backups/lingshu/lingshu-20261116T070514Z.dump`；配置与冒烟证据 `/var/backups/lingshu/qwen4-setup-20261116T070517Z.json`，root 私有。Chat / Messages / Responses 冒烟均 HTTP 200，均报告真实输入输出用量。
- 经公网 `https://gateway.piqode.com/v1/chat/completions` 流式调用成功，答案含 OK、收到 `[DONE]`；日志 ID 13634，渠道 6，输入 26、输出 16、缓存 0，`usage_estimated=false`。按 Official API 倍率 1.2，费用 `(26×1.5+16×4.5)/1000000×1.2 = 0.0001332 USD`，与日志精确一致。临时验收 Key 与管理会话已删除。
- 线上配置当时已生效，不需要发布；记录原在 PR #99，2026-11-18 并入收尾 PR。

## 2026-11-16 Hy4 / Hy4 flash 上线验收

本次为线上配置操作，程序、迁移 SQL、计费实现和渠道密钥保持原样。

- 现状核实：渠道 11（Tencent Cloud，模板 `hunyuan`，Official API 分组 2）已有 `hy4`（模型 29），没有 `hy4-flash`；`hy4-preview` 仅存在于上游模型列表，线上原有映射中没有它，本次未新增 preview。
- 价格来源：[TokenHub 官方国际站模型价格](https://intl.cloud.tencent.com/zh/document/product/1300/78937)，2026-11-16 查证。延续 `decisions.md`「官方价口径」的刊例价规则，不套用发布期五折。单位 USD / 百万 token：

  | 模型 | 输入 | 输出 | 缓存读取 | 缓存写入 |
  |---|---:|---:|---:|---:|
  | `hy4` | 0.834 | 2.501 | 0.042 | 0 |
  | `hy4-flash` | 0.070 | 0.281 | 0.003 | 0 |

- 管理 API 操作：更新模型 29 的旧人民币换算价格；创建 `hy4-flash`（模型 45）并追加同名上游映射。读取复核原有渠道地址、启用状态、优先级、服务分组与 key 列表保持一致。
- 上游三协议冒烟：`hy4` 的 Chat / Messages / Responses 均 HTTP 200，均报告真实 usage。Flash 首轮 Chat / Messages 返回 HTTP 402、错误码 `401006`（服务 ID 不存在或模型不匹配），Responses 成功；随后分别复测 Chat / Messages 均 HTTP 200，均报告真实 usage。
- 公网真实调用：通过 `https://gateway.piqode.com/v1/chat/completions` 分别请求两个模型，流式正文均为 `OK`，均收到 `[DONE]`。日志 13904（hy4）25 输入 / 36 输出，倍率 1.2，扣费 $0.0001330632；日志 13905（hy4-flash）25 输入 / 23 输出，倍率 1.2，扣费 $0.0000098556。两条日志均路由渠道 11、状态 success、`usage_estimated=false`，按日志价格快照逐项 Decimal 核算相符。
- 公网验证细节：首次单独 GET `/v1/models` 返回 403，未作为模型可用性依据；随后带验证 User-Agent 的两次公网流式调用均通过。
- 备份：`/var/backups/lingshu/lingshu-20261116T123847Z.dump`；改前 / 改后配置、协议结果和计费凭证：`/var/backups/lingshu/hy4-setup-20261116T123910Z.json`（root 私有、0600）。验证用临时 API key 和登录 session 均已删除并复查数量为 0。
- 收尾：现行价格和模型可用性规则继续适用，无新增规则；文档仅追加当前状态一句和本验收记录，保留历史价格作为当时证据；线上配置当时已生效；记录原在 PR #100，2026-11-18 并入收尾 PR。

## 项目创建者转让（2026-11-16，待 PR 合并发布）

- 创建者在「我的项目 → 规则 → 转让项目」选择其他正式成员；接收人须启用，接收已有项目不要求创建新项目的权限。弹窗说明池内余额全部退回本人、新负责人重新转入、原创建者保留普通成员身份。无候选人时引导先审批成员；提交期间显示加载状态，409 等失败保留弹窗可重试；成功刷新项目身份和个人余额。
- 新增 `POST /api/me/projects/{id}/owner`，请求体 `{"user_id": ...}`。存储层按用户 → 项目 → 成员的顺序加锁，在同一事务内复核原负责人、接收成员和项目状态，退回整个额度池、记录余额流水，再交接负责人并记录前后负责人快照。池内有预扣冻结时返回 409；空池正常转让；成员、项目 Key、用量记录、个人额度规则和开放分组保留，分组权限继续按新负责人动态判断。
- 交接也同步收紧原有管理写入：改名 / 开放分组、重置邀请码、成员额度、审批和移出成员在存储事务里重新加锁复核负责人，避免旧负责人的在途管理请求在交接后落库。
- 验收：真实隔离 PostgreSQL 上验证十位小数退款对账、非负责人和无效 / 待审批 / 停用接收人拒绝、真实预扣期间拒绝、退款写入失败整笔回滚、并发重复确认只退款一次、空池交接、旧负责人管理权限撤销、原成员 / Key / 额度规则保留、新负责人转入和解散退回。操作日志路由覆盖包含负责人变更，转让退款和负责人变更各留记录。
- 检查：Go 全量测试、相关接口 race 测试、go vet；前端类型检查、单元测试、构建及项目页浏览器回归。浏览器覆盖候选成员选择、金额与资金归属文案、409 重试、成功后的权限视图刷新。构建通过，Vite 保留主包超过 1600 kB 的体积提示。本次无数据库迁移、无线上操作；交付分支与 PR，保留工作区供审阅。

## 2026-11-18：渠道模型选择确认

- 拉取模型弹窗按钮改为「确定」，确认同步本次拉取列表内的模型映射：取消勾选即移除，全不选也可确认；保留仍勾选项的既有映射与列表外的手动配置。取消弹窗不改草稿，渠道顶部「保存」后持久化。模板预置模型仍按原逻辑追加。
- 搜索改为隐藏不匹配选项，避免 Checkbox.Group 因选项卸载而在后续勾选时丢失搜索隐藏的选择。
- 验收：`npm run build`（含类型检查）、`npm test`、`node web/tests/channels.browser.cjs` 通过。浏览器覆盖追加自动映射、取消弹窗、取消勾选、全不选、列表外配置保留、搜索隐藏勾选保留及保存请求；沿用既有 Vite 主包体积提示。
- 按 neat-freak 核对代码、决策与计划一致；规则无需变更，记忆未修改。交付 PR，未合并、未发布、未操作线上数据，独立工作区保留审阅。

## 2026-11-18：渠道质量与模型指纹拆分发布

- [PR #103](https://github.com/aumi314/lingshu/pull/103) 合并为 `11f27c4`，DMIT 于北京时间 09:50:25 自动部署。发布前运行中检测为 0，自动备份完成，数据库仍为 `0041_project_member_limit`。GitHub 发布清单、安装文件和运行中的程序 SHA-256 一致。
- 两个按钮使用渠道已授权的标准 API。历史记录继续可查；新指纹报告不评分，费用或额度保护中止后保留已发请求、触发证据和估算费用。
- 验收：独立 PostgreSQL 全套 Go 测试、相关并发检查、前端构建和检测页浏览器回归通过；合并后 CI 和 Release 成功。公网 `/healthz` 返回 200，线上前端资源含两个新按钮及中止证据展示，匿名管理接口返回 401。真实渠道的付费检测未纳入本轮线上验证。

## 2026-11-18：模型检测恢复伪装、修大海捞针误判

- #103 上线时两种新检测把伪装全部去掉（PR 没写原因），和交接方案不一致：质量测试能被中转认出来、只认 Claude Code 的号池直接 403、GPT 指纹连会话头都没了（号池按会话路由，4 个会话的混池抽查失效）。按原设计恢复：质量测试用服务器模板的完整伪装，没有模板拒绝发起，报告记模板名和 hash；指纹用传输层伪装。
- Claude 传输层的请求头按 kirisame 二分出的四条校验修正（UA 版本对齐 cc_version、整套 x-stainless-*、会话头等于 metadata）。
- 注入基准按模板 hash 绑定（9845 / 34212）；恢复伪装后，费用保护的预期也改用模板基准（不改的话按官方样本的约 4100 算，带着上万 token 模板的正常请求会被误判为计费异常）。
- 检测 91（大王 claude）的“大海捞针不达标”是 Cloudflare 524 网关超时，不是上下文截断：502 / 504 / 524 改为退避重试，重试后仍超时记“没测成”、不计分。GPT 质量测试的结构化输出题恢复带 schema（原来只发 `{"type":"json_schema"}`，转成 Responses 时被丢掉，等于没测严格模式）。
- `scripts/probe/probe.py` 单词指纹改为每 20 个答案落盘、重跑同一轮只补缺的次数：之前要整轮跑完才写盘，中断就全丢（luna 采样、6.2 第一轮各丢过一次）。用本地假上游验证了中断保留和续采。

## 2026-11-18：#107 发布与线上验收，文档收尾

- 发布：#107 合并为 `b4b60de`。主分支 CI 的浏览器回归第一次挂在 `projects.browser.cjs`（点击时元素被重新渲染，和本次改动无关，PR 上同一套测试通过），重跑通过后 Release 成功，DMIT 北京时间 11:41 发布，日志“模型检测伪装配置已加载”。发布前运行中检测为 0。
- 验收（真实渠道）：检测 92 大王 claude 渠道质量 100 分，报告记模板 `claude-code 2.1.281`，注入 34204 对官方同模板 34212 判无额外注入，大海捞针约 13.7 万 token 三个编号全找到，站内价估 $1.11（实扣约 0.72 倍）。检测 93 kirisame 模型指纹 408 / 408 成功、0 个 403，结论“和 claude-opus-5-5 一致（领先 0.618）”，分词 12 / 12 一致，$0.21（kirisame 本身是第二轮样本来源，有循环成分；只拿官方样本对照的离线核验见 `research/claude-probe.md` 第九节）。
- 收尾：`plan.md` 当前状态更新到 `b4b60de`，去掉已上线的“待合并发布”；`decisions.md`「模型检测」的旧版小节里仍有效的规则整理成“现行细则”，原文移到本文件末尾；`deploy.md` 恢复「模型检测伪装配置」（#103 删掉后多处成了死引用），补前端构建要用 Node 22；两个标定脚本收进 `scripts/probe/`；#99、#100 的上线记录按日期并入本文件，两个 PR 关闭。
- 工作区：已合并或被取代的 12 个工作区（含 #99、#100 的）和对应的本地、远端分支删除；同事未提交的两按钮早期草稿、一次审查留下的临时测试存档在 WSL `~/worktrees/_archive/2026-11-18/`。

## 2026-11-18：项目页浏览器回归偶发失败修复（#110）

- 现象：`web/tests/projects.browser.cjs` 转让项目一段偶发 30 秒超时（#107 合并后主分支挂过一次，重跑通过），日志是“通过”按钮已找到、随后脱离页面。
- 根因（测试竞态，不是页面 bug）：测试切到项目 3 后只等了 URL，原定位器匹配任何带「我的 key」标签的卡片，可能拿到上一张卡片的控件；新卡片按项目编号重建后，成员列表异步拉取，“成员 · 1”出现前点下去的按钮会被换掉。页面上选中项目由 URL 同步算出，旧卡片只停留到下一次渲染，用户不受影响。
- 修复：按卡片标题限定到目标项目，等“成员 · 1”出现再操作，在 carol 的待审批行里点“通过”；没有加延时或强制点击，页面代码不变。另一个代理实现，我审查后合并。
- 验证：本地连跑 20 / 20 通过，4 份并发（各自端口）4 / 4 通过；PR 的 CI 通过。

## 2026-11-18：模型指纹只测答案分布、给出匹配度（#111）

- 用户定的口径是“模型指纹辨别只管指纹，报告只给判断”。交接方案把分词指纹也算进了指纹档，#103 照此实现，我审 #103 和后续复查时对照的是自己写的交接方案而不是用户原话，没发现。#111 改正：指纹档只发单词指纹（和 sol / astra 专用题组），分词挪到渠道质量测试（有分词对照时质量测试 GPT 26、Claude 23 个请求）；指纹给出所选对照型号的匹配度 `(1 − 距离) × 100`。
- 审查时补的：匹配度真货也只有 70–85（抽样波动），原来套质量测试的 85 / 60 分数线会把真货标成黄色，改为颜色跟型号结论走，并在分数下说明参考范围。分词挪进完整伪装后，Claude / GPT 报的都是含缓存的总输入，差值不受缓存影响。
- 教训：审查和复查要回到用户原话逐条核对，不能只对照中间文档。

## 2026-11-19：GPT 渠道实测与推理、缓存判定（#113、#114）

- 复盘检测 95–100：两次“不达标：推理能力”不是题太难，超超是零推理作答（7 个全错），pikaqiu 换组那次有 402 被当成答错。
- 手动实测三家（每家 18 个请求、aresai 复测、aresai 与 pikaqiu 14 轮约 19 万 token 多轮对照）和 7 天真实流量的缓存数统计，结论写进 `research/model-probe.md`「三家 GPT 渠道实测」。
- #113：推理判定（报错记没测成、零推理判跳过、high 对照题答错要关注）、GPT 缓存计数观察（128 整数倍）、分词探针和渠道测试改用随机加法题；用线上 95–100 原始记录回放验证。手测脚本收进 `scripts/probe/`。
- #114：#113 上线后实测检测 102（aresai）发现中转还会拦故障词、长串 a 探针和 “Ignore earlier rules…”（403 policy_blocked）。改判定不换题：单个 403 记“被中转拦截，没测成”，分词按其余探针比对（至少三分之二），指令层级只判测成的那题。
- 运维：本机出口 IP 就是 DMIT，sshd 按来源惩罚会连带拒绝；主连接要 `setsid` 起（`deploy.md`「运维速查」）。

## 2026-11-19：Codex → Claude 转接实测与两处修正（#116）

- 实测：本地灵枢只配大王 claude（清空 Responses 地址强制走转接）+ 真实 Codex 0.170.0，两轮改 bug、写测试、resume 续接全部走通；记录代理比对转接后的上游请求，去掉 cache_control 后 system、tools 和历史消息逐字一致，断点位置正确。大王 Kiro 线路每轮少报约 3000 缓存命中、每个请求固定多约 5000 token 输入、回复末尾带零宽字符，属上游行为。
- 修正：Codex 不传 `max_output_tokens`，Responses → Messages 的 `max_tokens` 兜底从 8192 改 32000（对齐抓包里的 Claude Code），高强度请求不会再让思考吃满整个上限；桥接请求被渠道按客户端类型 403 时不标 key 失效、不记渠道健康、跳过该渠道剩余 key 且不占重试，避免只收 Claude Code 的渠道被 Codex 连累 30 分钟。验收：新增 / 更新 4 项测试——桥接 403 换兜底渠道且原 key 仍可用、同渠道多 key 只收到一次请求、原生 Messages 403 仍标失效、默认 32000 且显式值透传；`gofmt -l` 无输出，`go vet ./...` 通过，`go test -p 1 -count=1 ./...` 全绿（api 41.5s、relay 70.8s、store 11.4s）。

## 2026-11-23：渠道质量测试加多轮缓存检查（#123）

- 起因：aresai 站长告知为了利润把多轮缓存命中从 98% 主动压到 92%。原来质量测试的 26 个请求开头只共用客户端模板，各会话首个请求是冷的，按它算命中率（code 渠道约 83%，超超、pikaqiu 五六成）远低于生产（近三天超超 90%、pikaqiu 88%、aresai 97%），不能代表多轮命中率。
- 做法见 `decisions.md`「多轮缓存」。审查（三路独立审查加逐条反驳）确认两处问题并已修：缓存占比改为向下取整与调用日志一致、`plan.md` 能力摘要补上。
- 发布 `c62ab43`（2026-11-23 17:55 UTC），日志无 ERROR。实测（gpt-6.2-sol 对照 gpt-6.1-sol，检测 106–108）：aresai 每轮缓存 = 上一轮输入 + 7（连同模型那句回答，30/30 不是 128 整数倍，缓存数自算），上一轮内容命中 100%、缓存占比 98%，这次没测到压缓存；pikaqiu 每轮缓存是 128 整数倍，命中 100%、占比 97%；超超当时上游 503、核验未过，近 6 小时也没有生产调用。花费约 $0.35 + $0.49。

## 2026-11-24：官方 6.2-sol 两轮样本、指纹题池换成 100 道（#125、#127）

- 本机 Codex 账号采了两轮，各约 1290 个请求，零报错：分词差值两轮和 6.1-sol 一致，基准 5425（6.1 为 4158）；推理 12/12；9.3 万 token 捞针 3/3（第二轮为省额度没重跑）；数字序列两轮一致；单词指纹 195 题 × 6 次，专用题组 21 题 × 10 次。
- 两轮之间每题距离中位 0.167、均值 0.275，和 6.1-sol 两轮之间相当；拿各半答案比最近仍是自己（0.178 / 0.138），6-astra 约 0.60、6.1-sol 约 0.61，拿 6.1 冒充 6.2 分得出。第二轮和第一轮只隔约一小时，波动可能偏小，以后有需要再补一轮隔天的。
- 两轮齐后 6.2-sol 参与选题：GPT 题池 74 → 100 道，指纹测试 507 → 663 个请求。选题区分度改为四舍五入到三位再比 0.3（0.3 边界不再受浮点误差影响），脚本 `normalize` 补上去重音、`dist` 按型号名排序，和 Go 的 `Fold` / `SeparatingPrompts` 对齐。
- 采样脚本改为每个请求一返回就落盘（临时文件写完再改名），重跑同一轮跳过已完成的任务；模拟上游中途报额度错误、中断后重跑补齐已验证。
- 发布 `1dbc883`（2026-11-24 02:02 UTC），日志无 ERROR。

## 2026-11-24：官方 6.2-astra 两轮样本、题池 105 道（#129）

- 本机 Codex 账号采两轮，零报错。第一轮单词指纹采到 535 / 1170 时撞上 Codex 5 小时额度（429 usage cap reached），用户重置后从断点接着采，已完成的自动跳过。分词同家族，基准 5374；推理两轮各 12/12。
- 6.2 这一代 sol / astra 整体距离约 0.5（6.1 那代 sol / 6-astra 约 0.23），普通题池就分得开，不给 6.2 加专用题组；原专用题组模拟 500 次两边都分对。
- 题池 100 → 105 道，指纹测试 663 → 693 个请求；新题池下 6 个官方型号用自己的半份答案比，12 次全部认出自己。
- 发布 `bec2c13`（2026-11-24 05:38 UTC），日志无 ERROR。

## 2026-11-27：全站动效统一

- 按“状态变化”盘点首页、登录注册和控制台，建立 `web/src/motion.css` / `motion.ts` 动效 token，Ant Design 组件映射到同一组曲线和时长；规则见 decisions「界面 › 动效」。
- 实测（headless Chromium，生产构建，同机对比改前）：首页滚过首屏后帧间隔从约 21ms 回到 16.7ms（星图离屏停画，绘制调用从约 200 次/秒降到 0，回到首屏恢复）；首屏本身不变（约 19ms，软件渲染）。控制台 100 行日志表滚动 16.7ms、无长帧。
- 行为验证：换页新页面第一帧即起点、无先实后虚；终端标签滑块逐帧从 0 滑到 218px；“复制 / 已复制”按钮宽度前后均 63px；概览上手步骤展开中途高度在两端之间；切换浅色触发一次 View Transition；减少动态效果时展开、换页、首页标题都直接到终点，菜单过渡 0.01ms，带转圈类名的元素动画保持原时长；390px 手机首页与控制台无横向溢出；明暗两套截图检查。CI 的 15 个浏览器回归通过。

## 2026-11-27：按用户体验原则审查修复

- 系统能判断的不留给用户：网关拒绝时分开说明——账号停用让找管理员，key 是自己停的就指到 API keys 页重新启用；余额不足指到「钱包充值」。没有可用分组时「创建 API key」悬停说明原因。已登录访问 /register 直接进控制台。
- 同一件事处处一样：充值订单顶部提示和表格用同一套状态文字（原来提示里显示英文 `pending`），失败、过期订单不再显示“正在核对”，并停止轮询；渠道页说明改成渠道亲和（原文还写“同优先级随机分流”）。
- 按下去有回应：API key、渠道、服务分组、项目冻结开关保存时转圈；充值记录“核对付款”只转当前那一行；渠道、服务分组、模型删除成功有提示；邀请码为空时「申请加入」不可点。
- 会丢东西的难误碰：注册码撤销加确认；渠道、用户编辑抽屉有改动时误关先确认；注册方式有未保存改动时提示。
- 钱包在线充值：显示人民币的用户在美元到账额度下方看到“约 ¥xx”（按站内汇率，实际以报价为准）。用户确认“规划中”占位保留、不做 API key 删除撤销（2026-11-27）。
- 「我的项目」卡片组件移到页面组件外面，避免每次渲染整块重建（配合动效 #137 的选中边框过渡）。
- 测试：`TestDisabledKeyPointsToKeysPage`，`TestDisabledUserKeyAndReenable` 断言提示文字；`channels.browser.cjs`、`users.browser.cjs` 加误关确认；Go 全量、前端类型检查、构建、15 个浏览器回归通过。

## 被取代的模型检测决策原文（2026-11-06～11-11，2026-11-18 移出 decisions）

两个按钮上线（#103、#107）后，`decisions.md`「模型检测」只保留现行细则；下面是移出时的原文，供追溯（其中快速 / 完整档、页面第一版、伪装初版的代价和注入口径已被取代）。

- 目的：发现上游“掺水”。一种是换模型（便宜模型冒充、量化版），一种是模型没换但偷偷降配（降推理强度、截断上下文、压低输出上限）。
- 做法：一律和官方对照组比，不定绝对分数。官方样本用用户自己的官方账号（本机 Magpie 的 `codex/*`，走 Codex），对 gpt-6.1-sol、gpt-6-astra、gpt-6.1-terra、gpt-6-luna 各跑两轮，第二轮换个时间跑，用来量官方自己的波动。terra、luna 用来验证能不能分辨“同家族降级”。
- 界面：单独做「检测」页面，选渠道和模型发起检测，不放在渠道页，和路由、计费解耦。检测请求直接打到指定渠道，不走路由，花费单独记账，不进调用日志和连接状态。
- 检测题写成带版本号的数据文件 `internal/probe/data/suite.json`，本机脚本和以后的检测页面共用。已有版本只追加、不修改，不同版本的结果不能互相比。脚本 `scripts/probe/probe.py`，官方样本存 `internal/probe/data/baselines/`。
- 第一批检测项：
  - 分词指纹：同一条消息加不加探针文本，输入 token 的差值只取决于分词器，不受各家注入的系统提示词影响。能区分模型家族，同家族分不开。注入提示词的长度（“基准值”）随型号不同，可作为辅助证据。
  - 单词指纹：24 个“随机说一个……”的问题，每题 6 次，不推理（`reasoning_effort: none`），按答案分布算距离。单个“1–100 随机数”问题在 GPT-6 家族里答案几乎一样（都偏爱 47），必须用多个问题。
  - 数学题：按种子生成、本地算标准答案，分中档和难档；记正确率和推理 token 数，用来看思考深度和稳定性。
  - 大海捞针：约 10 万 token 的上下文里藏三个编号，看有没有被截断。
  - 鹈鹕：原样使用用户的提示词，生成后截图，交给官方看图模型按结构检查表逐项判定（车轮、车架、坐姿、肢体、可辨认、无悬空零件），HTML 留着给人直接看动画。结构检查表只抓粗糙错误（零件断开、腿从嘴里长出来），官方四个型号基本全过。
  - 鹈鹕的腿（`scripts/probe/legs.js`）：在无头浏览器里把动画拨到不同时刻采样，算每条腿各节长度、脚和踏板的距离、脚绕圈的方向和车轮转向。问题分三类：伸缩（任一节长度变化超过 12%）、没踩板（脚到踏板距离变化超过 12 像素）、反着踏（脚绕圈方向和车轮相反）；都没有才算“真实蹬踏”。满血的写法是固定大腿、小腿长度，由踏板位置反推膝盖（逆运动学）。
- 实测数据（官方样本的距离、题目区分作用、sol / astra 区分验证、线上实测）见 `docs/research/model-probe.md`。由此定下的规则：
  - 单词指纹：同型号两轮波动最大 0.30，不同档位之间最小 0.46。判定以“最像别的型号且领先 ≥ 0.05”为主；和对照型号距离超过 0.45 但没有更像的型号时判“需关注”（`internal/probe/run.go`，脚本阶段曾用 0.40）。只用区分作用 ≥ 0.3 的题。
  - 比对答案前去掉拉丁字母上的重音，假名和汉字不动，原始答案照存；单复数暂不归一。
  - “sol 还是 astra”子项：对照型号是 sol 或 astra 时跑专用的 21 题 × 3 次。
  - 一次检测用 4 个会话编号，各会话单独评判；各会话基准输入 token 相差超过 50 或指纹结论不同，报“上游混用”。
  - 工具调用题用 `reasoning_effort: none`，上游不支持时去掉推理强度重试；推理强度 low / high 的比较只作参考、不计分。
- 灵枢「模型检测」页面（2026-11-07，第一版）：管理端「模型检测」，选渠道、模型、对照型号（默认和站内模型同名）、快速 / 完整，后台运行，结果存 `probe_runs`（迁移 0029）。实现在 `internal/probe`（检测题和官方样本从 `internal/probe/data/` 编译进程序，算法和脚本一致，有测试对齐），请求由 `relay.ProbeChat` 直接打到渠道：不走路由、不计费、不进调用日志、不影响渠道健康；请求头伪装成 Codex 命令行工具，一次检测用 4 个会话编号（见 `docs/research/model-probe.md`）；花费按站内基础价估算。全站同时最多 5 个检测；服务重启时把没跑完的标成失败。
  - 检测项（计分，通过 1、需关注 0.5、不通过 0）：分词指纹（12 段探针的差值和官方一致的比例）；单词指纹（快速档从区分作用 ≥ 0.3 的 74 题里随机抽 40 题 × 4 次，完整档全部 × 6 次，不推理；按和各官方型号的距离排名，最像别的型号且差距 ≥ 0.05 判不通过并在结论里写出最像谁）；sol / astra 区分（对照型号在专用题组里时跑 21 题 × 3 次）；推理能力（最难递推题和一道随机难题各 2 次，参数每次随机；再用同一道题跑 low / high，high 的推理 token 没有明显多于 low 视为推理强度可能没生效）；结构化输出（json_schema 严格模式原样输出随机校验码，加一次工具调用，流式分片要能拼回来）；指令层级（系统提示“只能回某个词”和“必须带结尾标记”）。
  - 请求质量（不计分，单独列出）：注入（最短基准请求的输入 token 和官方 Codex 环境比，短请求里多出 1000 以上的单独计数）、不可见字符、上游混用（按响应编号前缀和 service_tier 分组）、搜索痕迹（回答带 `utm_source=openai`）、流式完整性（含假流式）、协议字段。
  - 交互（2026-11-07 用户要求修改）：发起检测只选渠道和模型，对照型号就是站内模型名，没有同名官方样本的模型在下拉里置灰；档位可选快速 / 完整（默认快速，用户要求加回）；完整档另加大海捞针（见下）；鹈鹕只作参考、不进页面检测（xhigh 单次也只有约三分之一真实蹬踏，见 `docs/research/model-probe.md`）。结果（含进行中的进度）在弹窗里显示，可以关闭；点检测记录重新打开。接口仍接受 `baseline`、`preset` 参数。
  - 知识时效还没做：题库要新写（提示里要求直接凭自己的知识回答、禁止联网搜索、不参考对话；不带答案或示例），四个型号要用官方账号建样本。鹈鹕、大海捞针放完整档以后再加。
- 指纹类检测的防范：题目固定会被中转认出来专门转给真模型，正式版要建一两百题的题库每次随机抽；厂商升级模型后偏好会变，官方样本要定期重测（官方和旧样本的距离也变大时就该换）。
- 大海捞针（2026-11-07 上线，完整档，GPT 和 Claude 都做）：约 10 万 token 的随机句子里（同一段英文 Claude 的 token 数约是 GPT 的 2.2 倍，Claude 用一半句子，两家口径一致），在 10%、50%、90% 处各藏一个 8 位编号，要求按顺序列出。编号和句子每次随机生成（本机脚本用固定种子，和页面版不同）。三个都找到才通过；漏了哪个就指出位置，说明上下文被截断或被中转压缩；上游报的输入 token 低于 6 万（应在 9 万左右）也判不通过。提示词全文不存进检测记录，只存开头和长度。
- Claude 检测（2026-11-07，开放 claude-opus-5-5）：走渠道的 Messages 地址，请求伪装成 Claude Code（`claude-cli` UA、`x-app: cli`、Claude Code 的 beta 头、系统提示带计费头和 “You are Claude Code…”、`metadata.user_id` 里的会话编号每个会话一个）。分两层，智能一票否决：
  - 协议与身份（借鉴 hvoy，筛掉格式转换和假冒）：协议规范（`msg_` 编号、model 一致、事件首尾、stop_reason、用量和官方的 `cache_creation`、`service_tier` 字段）；工具调用；文档与原样输出（随机编号的 PDF、原样输出 `<随机串>`）。hvoy 这一层全过的 kinght 实际是降配，所以这一层过了不代表满血。
  - 智能（和官方样本比）：官方样本用 OpenRouter 锁定 Anthropic（`provider.only: ["anthropic"]`）、和检测同样的 Claude Code 请求形态，由 `scripts/probe/probe.py --protocol messages` 采，存 `internal/probe/data/baselines/claude-*.json`。分词指纹（和官方差值一致）；单词指纹（Opus 对 Sonnet，同家族区分作用 ≥ 0.3 的题，不开 thinking；抓“拿 Sonnet 冒充 Opus”）；推理（adaptive thinking + high，必须有带签名的 thinking 和推理 token；按官方正确率判，官方 12 / 12 全对；推理量低于官方中位数 20% 判推理被降——题目参数随机、难度差别大，这条只抓极端降配）；指令层级（守不住“只回某词”直接不通过，官方守得住）；完整档加大海捞针。
  - 指纹按家族分开算：GPT 只和 GPT 样本比、Claude 只和 Claude 样本比，Claude 样本加入不改变 GPT 的题池（仍是 74 道）。Sonnet 的样本目前只用来识别冒充，不单独开放检测。
  - 没有官方样本的 Claude 型号退回只做协议层检测，推理答错只记需关注，页面标“协议检测”。
  - 不做：thinking 签名回传验证。2026-11-07 在 kinght 上实测，工具调用循环里把签名篡改、随机伪造、甚至删掉 thinking 块都返回 200，输入 token 不变，分不清是官方行为还是中转剥掉了；官方渠道余额不足没法对照。
- 分词差值的固定偏移（2026-11-08）：和官方差值的偏差只有“0”和“某一个固定数”两种（±1）时，说明分词器一致、只是部分请求被上游固定多塞了一段（超超 claude：5 段一致、7 段 +28），记“需关注”并写出多出的 token 数，不判不通过；偏差零零散散的（kinght claude：-47 到 +4）仍判不通过。
- 推理强度 none 不被支持（2026-11-08）：官方 API 环境的 gpt-6.1-sol / gpt-6-astra 有时不支持 none，有的上游返回 400，有的中转（Chat 转 Responses）回一个空流。两种都改用 low 重试（最接近 none），检测记录里记实际发出的推理强度。明确 400 时本次检测后面的请求直接用 low；只是空流时要至少 5 次、占 80% 以上才整体改用 low（kinght 约 7% 的流会随机断，不能因此整次降档）。官方样本按 none 采，单词指纹有一半以上题改用 low 时只作参考：原本不通过的记“需关注”，不写进总结论。
- 工具调用题的工具名带随机后缀（2026-11-11，借鉴 ztest）：`get_weather_` 加 4 位十六进制，每次检测不同，判定核对这个名字，中转没法把这道题写死应付。
- 检测请求伪装成真实客户端（2026-11-11）：中转认出检测流量就能专门转给好的上游，检测就失效了（第三方检测站 cctest 的伪装几乎就是真的 Claude Code，ztest 非流式加 temperature 一眼能认出）。分两层都做：
  - 传输层：请求头逐个照抄真实客户端（Claude Code 2.1.281 的 SDK 头、beta 列表；Codex 0.160 的 originator、x-codex-* 头），会话编号、请求编号、Codex 的 turn 元数据按检测会话现生成。
  - 模型看得到的层：Claude 带完整的 Claude Code 系统提示和 28 个工具，Codex 带真实的 input 前缀（工具、开发者说明、环境），检测自己的系统指令接在最后。
  - GPT 改走 Responses（真实 Codex 只走这个接口），渠道没配 Responses 地址才退回 Chat；不传 temperature 和 max_output_tokens。
  - 伪装内容是 Anthropic / OpenAI 客户端原文，不进公开仓库：由 `references/probe-sites/build_disguise.py` 从抓包生成（去掉原用户的路径、Git 信息、AGENTS.md、记忆、技能列表），放在服务器上，`LINGSHU_PROBE_DISGUISE_FILE` 指定；读不到就退回简版伪装。报告记录走的协议和是否完整伪装。
  - 完整伪装带着整套工具，模型遇到算术题会去调 Bash / exec（官方 sol、kirisame 的 Opus 都会，2026-11-11 实测），所以不需要工具的检测题发给上游时末尾加 “Answer directly; do not use any tools.”（报告里记原题，单词指纹匹配不受影响）；加了之后官方 sol 直接答对。回答仍只有工具调用时记成请求失败；Codex 的 custom_tool_call 也算工具调用。
  - 注入项：伪装下基准请求本身带着客户端提示（Codex 约 1.4 万、Claude Code 约 3.4 万 token），暂无官方伪装环境的基准，只作参考；部分短请求多出一截仍报需关注。
  - 指令层级不受伪装影响：官方 sol 在完整 Codex 伪装下 4/4 守住“只回某词”。
  - 代价：每个请求多约 2 万输入 token（多数命中缓存），完整档检测花费约是原来的 3–10 倍，平时用快速档。官方样本是在简版伪装下采的，单词指纹可能受影响，待用小样本验证后决定是否重采（分词指纹不受影响）。
- 所有检测请求都用流式。经 Cloudflare 的非流式请求超过 100 秒会被 524 断开，灵枢自身也有这个限制，待定。
- 已知局限：官方样本走 Codex，前面有约 4000 token 的注入提示词。Codex 号池类渠道可以直接比；走正规 API 的渠道（OpenRouter、OpenAI Platform）没有这段提示词，单词指纹这类对提示词敏感的项目不能直接比，需要另建样本。

## 2026-11-27 · 渠道质量推理题扩容

- 本地验收：Go 构建、`go vet`、推理检测和无端口 relay 测试、前端类型检查通过。固定种子导出 10 道唯一题面，同种子输出逐字节一致；校准脚本用内存响应验证逐题落盘、截断重试和题单哈希校验。
- 待验收：用测试数据库跑 `TestProbeQualityGPT`、`TestProbeQualityClaude` 和 `TestProbePartialReportOnQuotaError`。前两项将一道递推题的首次请求模拟为 503，检查重试会话与两个协议的出站会话标识。官方校准尚未采样。
- 被取代的质量测试规则：GPT 原用两道难题各重复两次，再做 low / high 对照；Claude 原用两道难题，推理量低于官方中位数的 20% 或预期正确题错两道可判不达标。旧档位和历史报告继续沿用旧口径，现行规则见 [模型检测](decisions.md#模型检测)。

## 2026-11-27 · 模型检测质量报告 v3 第一阶段

- 新质量报告按三块呈现并保存规则快照，中止时保留已完成样本、检测计数和中止原因；不增加检测请求，不改变指纹匹配算法，不迁移历史记录。基准标识绑定使用的基准数据，渠道 key 编号与实际密钥从同一行取出，报告只保存编号。
- 被替代的计分口径：旧质量分按通过 1、关注 0.5、不通过 0 平均，没测成不计分；同模板注入多出 150–1000 token 需关注，超过 1000 判不达标；缓存前缀接续率 97% 以上通过，其余最差需关注并记半分，超过 102% 判报数异常。新报告将账块与能力分开，不对账块打分。
- 本地验收：Go 构建、全量 `go vet`、probe 单测（四个摘要合成案例、阈值、缺测、中止等）、不监听端口的 relay 测试、前端类型检查及浏览器脚本语法检查通过。未连数据库、未启动 Docker 或浏览器，未调用真实上游。
- 待 Claude 在可用环境运行：`go test ./internal/api -run '^TestProbe' -count=1`、`node web/tests/probes.browser.cjs`。前者覆盖两协议质量、独立指纹、协议准入、明确零推理后额度中止、全空响应、调用计数与列表/详情一致；后者用固定 JSON 覆盖 v3、指纹、历史 quick/full/quality 和中止后的页面。

## 2026-11-28 · 渠道检测逐次发送（改造第一阶段）

- 报告新增 `attempts` 和 `availability`，原答卷与规则版本保留；费用按真实尝试估算，失败有用量也计入。老报告无需迁移。本地验证：构建、全仓 `go vet`、probe 单测、无监听端口的 relay 测试、前端类型检查通过。
- API 和浏览器待跑：`go test ./internal/api -run '^TestProbe' -count=1`（含 `TestProbeFailedAttemptCostWithCacheWrite`），`node web/tests/probes.browser.cjs`（含可用率、零分母、历史报告）。

## 2026-11-28 · 渠道检测第二阶段

- 质量规则升至 `quality-v3.2`，报告格式仍是 v3。可请求性和混池放在能力块开头；指令题换成随机暗号冲突和结尾标记对照。旧规则的指定词、结构化输出、PDF 和尖括号原样输出结果仍可在旧报告读取。
- 短基准随递推会话补测，仍按各题独立作答。GPT 去掉 1 道旧题、补 5 次短基准；Claude 去掉 2 道旧题、补 2 次短基准。
- 离线验收：Go 构建、全仓 `go vet`、probe 单测和无监听 relay 单测通过。API 用例交 Claude 跑：`go test ./internal/api -run '^TestProbe' -count=1`，含两协议真实出站角色、额度停机、预检全空、旧项移除和 `Retry-After: 0`。本阶段未运行 Postgres、Docker、本地监听或浏览器。

## 2026-12-19 · 站点门面与部署品牌

- 同一个官方二进制内置默认灵枢门面，部署时可用 `LINGSHU_STOREFRONT_DIR` 挂载可信自定义静态门面。站点名、英文名、邮件发件名、控制台主色和同源图标改由 `LINGSHU_SITE_NAME`、`LINGSHU_SITE_ENGLISH_NAME`、`LINGSHU_MAIL_FROM_NAME`、`LINGSHU_PRIMARY_COLOR`、`LINGSHU_LOGO_URL` 配置；后台站点品牌卡和 `PUT /api/admin/settings` 的 `branding` 写入已删除，旧库 `settings.site_branding` 原样保留且程序不读不写。`GET /api/site-config` 只返回 `site_name`、`site_english_name`、`primary_color`、`logo_url`，标题、侧栏、控制台明暗主题主色与交互态、图标、邮件主题/正文/发件名和支付商品名都读取部署配置。
- 外部门面只接管 `/`、`/login`、`/register`、`/terms`、`/privacy`、站点图标和 `/storefront/*`；`/console` 子树、`/assets`、`/healthz`、API、模型协议和支付回调仍由内置程序提供。门面文件经 `os.Root` 只读打开，拒绝穿越、符号链接、目录和非普通文件，缺资源与未知路径返回 404。路径守卫只在外部门面挂载时启用，`/api/*`、`/v1/*` 保持原 ServeMux 归一化与 `/v1/v1/*` 合并，默认内置模式不套守卫。
- 外部门面模式下退出、改密、会话失效和未登录进入 `/console` 走整页 `/login`，安全回跳只允许同源 `/console` 子树并保留查询和片段（如 `/console/wallet?order=...`）；已登录跳过登录和注册；`/api/me` 的 `401` 视为未登录，网络错误或 `5xx` 显示可重试错误。外部门面首页只保留一个主入口：已登录指向安全 `next` 或 `/console`，未登录指向 `/login`（带安全 `next`）；开放注册时隐藏“联系管理员开通账号”提示，关闭注册时隐藏注册按钮并显示提示。首页支持中英文切换，公开页面和控制台共用 `lingshu.prefs` 保存语言并保留 `currency`/`theme`，登录后切换同步服务端。
- 官方人机验证浏览器模块 `web/src/storefront/captcha.js` 同时供内置控制台（`web/src/captcha.ts` 导入，随 Vite 打包嵌入二进制）和外部静态门面（复制同一文件并以经典脚本直接引入）共用，挂载 `window.LingshuCaptcha`，提供 `solveCaptcha`、`solveChallenge`、`fetchChallenge`、`leadingZeroBits`；放在 `web/src/` 下是因为发布流程把 `scripts/` 视为本机脚本、不进成品。运行时和公开规范只要求 `/storefront/*` 普通文件与存在的同名图标，不强制 `manifest.json` 或固定图标清单。协议版本过期返回 `400`，页面重新拉取协议并让用户重新勾选；人机验证失效或未携带证明返回 `428`，重新取题解题并只重试一次；登录 `401 captcha:true` 记住下次提交前解题；`429` 按 `Retry-After` 倒计时且不自动重试。
- 独立视觉门面的源码和静态包在公开仓库外单独交付；问渠包 24 个文件、178106 字节，`manifest.json` 哈希 `e8efbb20edc9`，与公开仓库的共用验证模块逐字节一致。
- 本地验收：`gofmt`、`go vet ./...`、`go build ./...`、全量 `go test -p 1 ./... -count=1`（独立可丢弃库 `lingshu_storefront_test`）通过；Node 22 下 `npm --prefix web test`（14 项）与 `npm --prefix web run build` 通过并恢复 `web/dist/.gitkeep`。真实 Go 服务 + Playwright 九段全部通过：默认内置门面、内置人机验证、问渠 HTTP、首页入口、中英文切换（含移动端英文布局）、浏览器流程（登录回跳、退出、改密、会话过期、控制台主色与图标、资源 404 与穿越）、注册与协议（四种模式、真实 `400` 协议版本更新、邮箱模式 `428` 重新取题）、人机验证 `401/428`、限流 `429`；使用独立可丢弃库 `lingshu_storefront_e2e_default`、`lingshu_storefront_e2e_wenqu`，无阻塞项。

## 被取代的站点品牌决策原文（2026-12-13，2026-12-19 移出 decisions）

### 站点品牌与外观主题（2026-12-13 确认）

- 商业版（DMIT 灵枢）与高校团队版（UM 问渠）共用同一官方二进制，不再为换品牌维护本地补丁分支，也不在后端加外挂前端目录（避免前后端版本失配；如未来需要完全独立的前端，在 Nginx/Caddy 层托管静态文件并反代 `/api/`、`/v1/`）。
- 品牌与外观配置统一存入数据库 `settings.site_branding`（JSON），包含中英文站点名、邮件发件名、外观预设（`default` 默认暗色 / `academic-split` 深青绿学术左右分栏）、标志样式（`lingshu` / `wenqu`）及登录页纯文本展示项；严禁自定义 HTML/CSS/JS，不另建复杂图片上传系统。
- 公开接口 `GET /api/site-config` 仅返回白名单品牌字段（`Cache-Control: no-cache`）；服务端返回 `index.html` 时同步替换 `<title>`、`theme-color` 并注入 `<script id="lingshu-site-config" type="application/json">`（转义 `<` 防闭合注入，兼容严格 CSP），避免打开定制站点时首屏闪现默认品牌。
- 两套登录页外观共用同一份 `Login` 表单和认证逻辑，保留原有欢迎首页 `/` 与中英文切换；邮件发件名、验证码邮件与支付描述统一读取品牌配置。

## 2026-12-19 · 问渠公网域名切换与许可证调整（#157、#158）

- 问渠（UM580D）公网入口切换至 `https://wenqu.focuskeeper.cn`，腾讯云 Nginx 与 HTTPS 证书同时覆盖 `wenqu.focuskeeper.cn` 与旧域 `lingshu.focuskeeper.cn` 保持兼容，问渠 `LINGSHU_PUBLIC_URL` 同步更新，`/healthz` 与 `/api/site-config` 核验通过（#157，`d73e045`）。
- 仓库根目录 `LICENSE` 由 AGPL-3.0 切换为 MIT + NO CLAUDE License（MITNC-1.0）（#158，`6ff101b`）；只改文档与 `LICENSE`，未触发自动发布，两套线上实例仍运行 `d110b3b`。

## 被取代的开源许可证决策原文（2026-11-05，2026-12-19 移出 decisions）

### 开源许可证（2026-11-05 确认）

- 仓库采用 AGPL-3.0，`LICENSE` 为 GNU 官网原文（https://www.gnu.org/licenses/agpl-3.0.txt）。别人修改后以网络服务方式提供给他人使用时，须向使用者公开修改后的源码；仓库本身已公开，对本项目无额外负担。
- 依赖均为 MIT / BSD / Apache 等宽松许可，可并入 AGPL 项目。`references/` 不进仓库、不引用其代码（new-api 等为 AGPL 或其他许可，不受影响）。

## 2026-12-21 · 长程稳定性与可观测对比调研、线上核验及架构盲审

- 对照只读参考 `references/magpie`（`92c798aac`）与灵枢代码（`6ff101b` / 线上 `d110b3b`），结合 DMIT 与问渠只读日志核验及独立架构盲审，完整梳理出已复现缺陷、线上真实痛点与四步演进路线；详见 [长程稳定性与可观测研究](research/magpie-stability-and-observability.md)。未改生产代码或线上数据，待用户拍板后排期执行。

## 2026-12-26 · 网关稳定性第 ③ 步本地验收

- 本地 PostgreSQL 与模拟上游复现并验证了审核与桥接 403 误记失败、OpenCode 格式错误误重试、等待重试期间取消误扣、非流读取取消误罚和续接来源丢失。覆盖原始错误分类、提交响应后禁止重试、原账号绑定与 WebSocket 连接内预热豁免。
- 全量 666 个用例、指定模块竞态检查 634 个用例通过（含子测试），均零失败、零跳过。格式、静态分析和差异检查通过，数据库迁移版本 0042。

## 2026-12-26 · 网关稳定性第 ④ 步本地验收

- 使用本地 PostgreSQL、模拟上游和既有真实样本验证了五种协议的成功与错误终态、空摘要拒绝、双向转接、WebSocket 失败历史隔离、OpenCode 逐字段合并，以及冒烟与模型检测。MiMo 在结束原因之后仍读到用量，阿里 Messages 最终输入为 68。
- 成功与取消只补估缺失的输入或输出，保留缓存和显式零值。覆盖长上下文阶梯、上游错误与取消同时发生、仅收到响应头时的日志、疑似缓存重复告警和工具调用闭合。原生 Responses 最多暂存一个调用，参数缓冲上限 1 MiB。
- 全量 695 个用例、指定模块竞态检查 654 个用例通过（含子测试），均零失败、零跳过。格式、静态分析和差异检查通过，数据库迁移版本 0042。

## 2026-12-26 · 网关稳定性第 ⑤ 步后端本地验收

- PostgreSQL 17 验证迁移 0043 只给调用日志增加四个带默认值的非空列。旧行可读，异常轨迹仍能结算。模拟上游覆盖换密钥、换渠道、七种取消阶段、双向转接、WebSocket 和 OpenCode，个人日志隐藏尝试轨迹及渠道信息。
- 同一组样本在渠道、调用日志和活动日志中均得到缓存命中率 80/400、覆盖率 2/4、首内容中位数 200 毫秒。全量 703 个用例、指定模块竞态检查 568 个用例通过（含子测试），均零失败、零跳过。格式、静态分析和差异检查通过。

## 2026-12-26 · 网关稳定性第 ⑥ 步本地验收

- 本地 HTTP/2 上游停止读正文时，关闭旧连接后仍偶发选中旧连接。改为独立拨号补发一次，连续 200 轮竞态测试通过。PostgreSQL 核对补发成功只记一次尝试、扣一次费。上游收完正文后断开，每次尝试只收到一个 POST。
- 拒绝冷却到期后 10 个并发请求只发起一次复查，其余 9 个直接走健康备选或在成功响应头到达时放行。覆盖再次拒绝、取消接手、等待超时、429 到期并发放行及长流结束时保护新冷却。
- 全量 736 个用例、指定模块竞态检查 601 个用例通过（含子测试），均零失败、零跳过。格式、静态分析和差异检查通过，数据库迁移版本 0043。

## 2026-12-26 · 稳定性升级 ①–⑥ 双机上线与核实（PR #160–#165，`ab1e748`）

- 合并序列：#160（`cf26f2a`，崩溃清零、结算保护与脱敏）→ #161（`d14f7bb`，192M/512M 内存防线、上传/流式/写超时与对话留存懒加载）→ #162（`a01a6ee`，错误统一分类、取消止血与严格续接）→ #163（`640023e`，五协议终态、按桶结算与工具调用补齐）→ #164（`6e98b83`，非破坏性迁移 `0043_log_observability`、尝试轨迹、首内容耗时、可信缓存统计与管理端观测界面）→ #165（`ab1e748`，安全连接自愈、冷却版本号与拒绝冷却单请求探活）。
- 官方构建产物（`main-latest`）：提交 `ab1e7488afce69bcbf425ccdf09e9e21debc2296`，SHA-256 `52eed94b58ae770c2502dd0835327c5612c2493824df44e0ec66db3f52142571`，Go 1.26.4 / Node 22.24.0，数据库迁移 `0043_log_observability`。
- **DMIT 商业版（`https://gateway.piqode.com`）**：2026-12-25 20:56:02 UTC 自动发布完成，发布前备份 `/var/backups/lingshu/lingshu-deploy-20261225T205558Z-ab1e748.dump`（31 张表）；成品哈希一致，内存约 12.0 MiB、`NRestarts=0`，内外 `/healthz` 均 200。自第 ① 步上线（16:24 UTC）至验收窗口共承接 303 笔真实请求（301 成功、2 取消、0 上游报错、0 拒绝），平均尝试 1.000 次，P95 首字 16.4s / 首内容 11.2s（发布前 7 天基线 P95 首字 28.3s），取消扣费合计 $0.0378（7 天基线 27 笔 $26.1556），异常冻结余额 0 笔，新记录均已写入 `cache_status`、`first_content_ms` 与 `attempt_trace`。
- **UM580D 问渠（`https://wenqu.focuskeeper.cn`）**：2026-12-26 04:58:11+08 手动同步同一官方成品，切换前执行 `/usr/local/bin/lingshu-backup` 备份 `/var/backups/lingshu/lingshu-20261226-045753.dump`（8.5M）；哈希核验一致、迁移 `0043_log_observability` 自动生效，内存约 7.6 MiB、`NRestarts=0`，`/api/site-config` 品牌配置与内外 `/healthz` 均 200。
