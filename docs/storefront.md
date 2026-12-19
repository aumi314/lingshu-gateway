# 站点门面开发与部署规范

同一个灵枢（Lingshu）二进制内置默认灵枢门面；部署时可用 `LINGSHU_STOREFRONT_DIR` 挂载一份可信的外部静态门面。品牌来自部署环境变量，不写数据库、不在后台编辑。外部门面只接管公开页面与独立资源，控制台、API、协议入口和支付回调仍由内置程序提供。

本文按真实请求与响应描述门面需要实现的行为，供 AI 开发者从零实现或审查一套外部门面。可直接复用的官方人机验证浏览器模块在 `web/src/storefront/captcha.js`。

## 1. 环境变量

| 变量 | 默认值 | 说明 |
|---|---|---|
| `LINGSHU_SITE_NAME` | `灵枢` | 中文站点名，最多 40 个字符，不能含控制字符 |
| `LINGSHU_SITE_ENGLISH_NAME` | `Lingshu` | 英文站点名，最多 40 个字符 |
| `LINGSHU_MAIL_FROM_NAME` | 空 | 邮件发件人显示名；留空依次回退英文名、中文站点名 |
| `LINGSHU_PRIMARY_COLOR` | `#4d6bfe` | 控制台与交互主色，只接受 `#rrggbb` |
| `LINGSHU_LOGO_URL` | 空 | 同源根路径（以 `/` 开头、不能以 `//` 开头，禁止外链、空白、反斜杠、空路径段、点段、编码分隔符和查询/片段）；留空时内置控制台继续使用灵枢标志 |
| `LINGSHU_STOREFRONT_DIR` | 空 | 外部静态门面目录；空表示使用内置灵枢门面 |

这套配置作用于：页面 `<title>`、控制台侧栏与欢迎页、控制台明暗主题的主色和交互态、站点图标、系统邮件主题/正文/发件名、支付商品名。默认值保持灵枢原有体验。

`GET /api/site-config` 只返回展示必要字段，并带 `Cache-Control: no-cache`：

```json
{
  "site_name": "示例站点",
  "site_english_name": "Example",
  "primary_color": "#123456",
  "logo_url": "/storefront/logo.svg"
}
```

默认配置下返回 `{"site_name":"灵枢","site_english_name":"Lingshu","primary_color":"#4d6bfe","logo_url":""}`。邮件发件名等内部配置不出现在公开响应里。

## 2. 路由归属

外部门面存在时，公开页面由 `LINGSHU_STOREFRONT_DIR` 下的静态文件提供：

| 路径 | 外部文件 | 说明 |
|---|---|---|
| `/` | `index.html` | 首页 |
| `/login` | `login.html` | 登录页 |
| `/register` | `register.html` | 注册页 |
| `/terms` | `terms.html` | 用户协议阅读页 |
| `/privacy` | `privacy.html` | 隐私政策阅读页 |
| `/favicon.ico`、`/favicon.svg`、`/apple-touch-icon.png`、`/favicon-16x16.png`、`/favicon-32x32.png`、`/favicon-48x48.png`、`/favicon-96x96.png`、`/favicon-192x192.png`、`/favicon-512x512.png` | 同名根文件 | 站点图标 |
| `/storefront/*` | `storefront/*` | 独立 CSS、JS、图片、字体等资源 |

站点图标按同名文件按需提供，不要求九个全部存在；请求缺失的图标返回 404。

始终由内置程序提供、外部门面不能接管：

- `/console` 及其子树（内置控制台 SPA）
- `/assets` 与 `/assets/*`（内置前端构建产物）
- `/healthz`（健康检查）
- `/api/*`（含登录、注册、用户、管理、支付回调 `/api/payments/{provider}/{version}/{environment}/notify`）
- `/v1/*`（模型网关 API）

外部门面页面只接受 `GET` 和 `HEAD`；其他方法返回 `404`。未知路径、缺失页面、缺失图标、缺失 `/storefront/*` 资源、目录、符号链接和非法路径都返回 `404`，不回退到 SPA。

外部门面挂载时，服务端在进入 `ServeMux` 前只拦截非网关路径中的点段、空段、反斜杠、控制字符和编码分隔符（`%2e`、`%2f`、`%5c`、`%00`）；清理后仍落在 `/api` 或 `/v1` 下的路径保持原 ServeMux 归一化行为，`/v1/v1/*` 仍由 `relay.CollapseDoubleV1` 合并。未设置 `LINGSHU_STOREFRONT_DIR` 时不套这层守卫，默认内置行为不变。

内置路由（未设置 `LINGSHU_STOREFRONT_DIR`）保持原 SPA 行为：`/`、`/login`、`/register`、`/terms`、`/privacy`、`/console` 都返回内置 `index.html`，由 React Router 处理。服务端在返回内置 `index.html` 时替换 `<title>`、按 `LINGSHU_LOGO_URL` 替换图标链接，并注入：

```html
<script id="lingshu-site-config" type="application/json">{...}</script>
<script id="lingshu-runtime" type="application/json">{"external_storefront":false}</script>
```

JSON 中的 `<`、`>`、`&`、U+2028、U+2029 会被转义，防止闭合脚本标签。挂载外部门面时，内置控制台 `/console` 的 `index.html` 仍由服务端注入同样两个标签，其中 `external_storefront` 为 `true`，控制台据此把退出、改密、会话失效和未登录访问 `/console` 改为整页跳转外部门面 `/login`；外部静态门面自己的页面不需要注入这两个标签，但可以自行读取 `/api/site-config`。

## 3. 静态资源与响应头

外部门面 HTML 响应带以下安全头：

```text
Content-Type: text/html; charset=utf-8
Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'; worker-src 'none'
X-Content-Type-Options: nosniff
Referrer-Policy: same-origin
Cache-Control: no-cache
```

这意味着：

- 脚本只能从同源加载，不能内联 `<script>`、不能写 `onclick` 等内联事件处理器，不能加载外站脚本。
- 不能注册 Service Worker（`worker-src 'none'`），也不能创建 Web Worker；包内不应出现 `sw.js`、`service-worker.js`、`workbox-*.js`。
- 样式只允许同源样式表，`<style>` 与 `style` 属性可用；禁止 `@import` 与外链字体/图片。
- 图片允许同源和 `data:image/*`；字体允许同源和 `data:`。
- 表单只能提交到同源地址；接口请求（`fetch`/XHR）只能同源。

`/storefront/*` 资源的缓存策略：

- 文件名符合 `\.[0-9a-fA-F]{8,}\.`（如 `styles.ef1dadfdfdbb.css`）时返回 `Cache-Control: public, max-age=31536000, immutable`。
- 其余资源返回 `Cache-Control: no-cache`。
- 根目录图标返回 `Cache-Control: public, max-age=86400`。

## 4. 认证接口真实契约

所有接口都在同源 `/api` 下。浏览器写请求需要 `Content-Type: application/json`，并带同源 `Origin`（或同源 `Referer`）；否则返回 `403` 或 `415`。成功响应通常是 `{"ok":true}` 或具体对象；错误响应是 `{"error":"中文提示"}`，页面应直接显示 `error` 字段。

### 4.1 注册方式

`GET /api/auth/registration` 无需登录：

```json
{"enabled": true, "mode": "both", "code_required": true, "email_required": true}
```

- `mode`：`manual`（关闭）、`open`（仅用户名密码）、`code`（注册码）、`email`（邮箱验证码）、`both`（注册码 + 邮箱验证码）。
- 兼容旧字段：若缺少 `enabled`，可由 `mode` 推导；`code`/`both` 表示需要注册码，`email`/`both` 表示需要邮箱验证码。
- 关闭注册时登录页底部显示“首次使用，请联系课题组管理员开通账号”一类提示，不显示注册入口；开放时显示注册链接。

### 4.2 协议与隐私

`GET /api/auth/legal` 无需登录：

```json
{"user_agreement": "协议全文（纯文本）", "privacy_policy": "隐私政策全文（纯文本）", "version": "16 位版本号"}
```

- 字段必须都是字符串且 `version` 非空；结构不对按读取失败处理。
- 任一份文档去掉首尾空白后非空，即视为需要同意：注册页必须显示勾选框，提交时带 `legal_accepted: true` 和当前 `legal_version`。
- 两份文档都为空时，不显示勾选框，也不提交 `legal_accepted`/`legal_version`。
- 读取失败时阻止注册提交，提供“重新加载”按钮；不要把“读不到协议”当成“没有协议”。
- `/terms`、`/privacy` 读取同一接口，用 `textContent` 原样展示（CSS `white-space: pre-wrap` 保留换行）；对应文档为空时显示“管理员还没有发布这份文档”，读取失败时显示错误和重试。

### 4.3 人机验证（工作量证明）

`POST /api/auth/challenge` 请求体 `{}`，返回：

```json
{"token": "随机串.过期时间.签名", "difficulty": 16}
```

浏览器需要找一个十进制 `nonce`（长度不超过 20），使 `SHA-256(token + ":" + nonce)` 的二进制前 `difficulty` 位全部为 0。`difficulty` 为 0 时 `nonce` 可直接用 `"0"`。题目 5 分钟内有效，且每道题只能成功使用一次。

建议按批并发计算（例如每批 500 个）避免阻塞页面；验证过程中按钮显示“正在进行人机验证…”。`/api/auth/challenge` 自身限流：每 IP 每分钟 30 次、突发 10 次，超限返回 `429` 和 `Retry-After`。

#### 官方浏览器模块

公开仓库的 `web/src/storefront/captcha.js` 是可直接复用的官方实现（无依赖、经典脚本，不写 `import`/`export`；内置控制台 `web/src/captcha.ts` 直接引用同一文件并随前端打包，两边只有这一份算法）。把它复制到门面的 `/storefront/` 下并按内容哈希命名，页面在 `common.js` 之前引入：

```html
<script src="/storefront/captcha.<12位内容哈希>.js" defer></script>
<script src="/storefront/common.<12位内容哈希>.js" defer></script>
```

模块挂载为 `window.LingshuCaptcha`：

| 方法 | 说明 |
|---|---|
| `solveCaptcha(options?)` | 请求 `/api/auth/challenge`、解题并返回 `{ captcha_token, captcha_nonce }` |
| `solveChallenge(token, difficulty, options?)` | 只算工作量证明，返回十进制 `nonce` 字符串；`difficulty <= 0` 直接返回 `"0"` |
| `fetchChallenge(options?)` | 只取题，返回 `{ token, difficulty }` |
| `leadingZeroBits(buffer)` | 计算摘要二进制前缀连续 0 的位数 |

`options` 支持 `challengeUrl`（默认 `/api/auth/challenge`）、`request`（自定义取题函数，例如复用页面的 `post` 与错误处理）、`fetch`（默认 `window.fetch`）、`batchSize`（默认 500）。直接用默认 `fetch` 取题时，非 2xx 会抛出带 `status`、`retryAfter`、`data` 的 `Error`，页面可以据此处理取题 `429`。

```js
// 发码示例：先解题，428 时重新取题只重试一次，429 按 Retry-After 倒计时。
async function sendEmailCode(email) {
  let proof = await LingshuCaptcha.solveCaptcha()
  let resp = await fetch('/api/auth/email-code', {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, ...proof }),
  })
  if (resp.status === 428) {
    proof = await LingshuCaptcha.solveCaptcha()
    resp = await fetch('/api/auth/email-code', {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ email, ...proof }),
    })
  }
  if (resp.status === 429) {
    const seconds = Number(resp.headers.get('Retry-After')) || 60
    // 按 seconds 倒计时禁用发送按钮，不要自动重试。
  }
  return resp
}
```

需要复用页面自己的 `ApiError` 时，传入 `request`：

```js
const proof = await LingshuCaptcha.solveCaptcha({
  request: (path, body) => post(path, body),
})
```

#### 状态码区分（400 与 428）

- **协议过期是 `400`**：`POST /api/auth/register` 的协议版本与当前版本不一致时返回 `400 {"error":"协议版本已更新，请重新阅读后同意"}`。客户端应重新拉取 `/api/auth/legal`、更新 `legal_version`、清空勾选并让用户重新阅读同意后再提交；不要把它当成人机验证，也不要自动重放注册请求。
- **需要人机验证是 `428`**：登录返回 `428 {"error":"需要人机验证，请重试","captcha":true}`，发邮箱验证码返回 `428 {"error":"请完成人机验证后重试","captcha":true}`。题目过期、已被使用或未携带有效证明都表现为 `428`（没有单独的“验证码过期 400”）；客户端重新取题、解题并重试一次，仍失败就显示错误，不要循环。
- **登录 `401` 带 `captcha:true`**：表示这次是用户名或密码错误，同时下一次登录前需要先解题；它不是 `428`，页面记住标记后在下一次提交前解题即可。
- **`429`**：取题、登录锁定或发码限流，带 `Retry-After`（秒）；按秒数倒计时，不自动重试。

### 4.4 登录

`POST /api/auth/login`：

```json
{"username":"alice","password":"secret","captcha_token":"...","captcha_nonce":"12345"}
```

- 首次提交可以不带 `captcha_token`/`captcha_nonce`。
- `200 {"ok":true}`：设置 `lingshu_session` cookie（`HttpOnly`、`SameSite=Lax`，HTTPS 下带 `Secure`），会话 30 天。
- `401 {"error":"用户名或密码错误","captcha":false}`：用户名或密码错误。若 `captcha:true`，下一次登录需要先算 PoW 再提交。
- `428 {"error":"需要人机验证，请重试","captcha":true}`：当前请求需要人机验证。客户端应调用 `/api/auth/challenge` 解题，然后用新的 `captcha_token`/`captcha_nonce` 重试一次；不要死循环。
- `429`：登录频率超限或密码错误次数过多被临时锁定。响应头有 `Retry-After`（秒），响应体是 `{"error":"..."}`。页面显示服务端提示，并按 `Retry-After` 禁用提交按钮倒计时，不自动重试。
- `403 {"error":"账号已被停用，请联系管理员"}`：账号停用。
- `400`：请求格式不对。

同一用户名失败 2 次后要求人机验证，5 次后锁定 15 分钟；同一 IP 失败 5 次后要求人机验证，30 次后锁定。

### 4.5 当前会话

`GET /api/me`：

- `200`：返回 `{"user":{...},"cny_per_usd":"...","timezone":"Asia/Shanghai","timezone_label":"北京时间"}`，表示已登录。
- `401 {"error":"请先登录"}`：未登录或会话已失效。
- 网络错误、超时、`5xx`：不能当成未登录。页面应保留错误状态并提供“重试”，不要直接跳到登录表单或循环刷新。

登录页、注册页和首页加载时先调用 `/api/me`：

- `200`：已登录，直接整页跳转到安全 `next` 或 `/console`，跳过登录/注册。
- `401`：显示登录/注册内容。
- 其他错误：显示“无法确认登录状态”+ 具体错误 + 重试按钮。

### 4.6 退出与改密

`POST /api/auth/logout`（无请求体或 `{}`）：删除当前会话并清除 cookie，返回 `200 {"ok":true}`。

`PUT /api/me/password`：

```json
{"old_password":"旧密码","new_password":"至少 12 位的新密码"}
```

- `200 {"ok":true}`：密码已更新，该用户所有会话立即失效，当前设备也必须重新登录。
- `400`：当前密码不对或新密码不足 12 位。

外部门面模式下，退出、改密成功、会话失效以及未登录访问 `/console` 都要走整页 `/login`（外部登录页），不要停留在内置 SPA 的 `/login` 路由。默认内置模式下保持原 SPA 行为。

### 4.7 发送邮箱验证码

仅当注册开放且 `email_required` 为真时可用，否则 `403 {"error":"邮箱认证未开放"}`。

`POST /api/auth/email-code`：

```json
{"email":"name@example.com","captcha_token":"...","captcha_nonce":"..."}
```

- 发码前必须先完成一次 PoW。
- `200 {"retry_after":60}`：验证码已提交发送（15 分钟内有效），按钮进入 60 秒倒计时。
- `428 {"error":"请完成人机验证后重试","captcha":true}`：重新取题、解题并重试一次。
- `429`：单 IP 每分钟最多 5 次，超频返回 `{"error":"请求太频繁，请一分钟后再试","retry_after":60}`；同一邮箱 60 秒内重复发送返回 `{"error":"请等待 60 秒后再发送验证码","retry_after":60}`。两种情况都带 `Retry-After: 60`，按 `retry_after` 或 `Retry-After` 倒计时，不自动重试。
- `409 {"error":"邮箱已注册"}`：邮箱已被使用。
- `400 {"error":"邮箱格式不对"}`。

### 4.8 注册

`POST /api/auth/register`：

```json
{
  "username": "alice",
  "password": "至少 12 位",
  "code": "注册码（仅 code_required 时提交）",
  "email": "name@example.com（仅 email_required 时提交）",
  "email_code": "6 位数字（仅 email_required 时提交）",
  "legal_accepted": true,
  "legal_version": "当前协议版本（仅配置了协议时提交）"
}
```

- 只提交当前注册方式要求的字段；例如未要求注册码时不要发送 `code`。
- 用户名必填，最多 64 个字符；密码至少 12 位；邮箱验证码必须是 6 位数字。
- `201 {"status":"created"}`：创建成功并自动登录（设置会话 cookie）。页面随后整页跳转到安全 `next` 或 `/console`。
- `400`：用户名/密码/验证码/注册码/协议校验失败；协议版本过期时提示“协议版本已更新，请重新阅读后同意”，客户端应重新拉取协议并让用户重新勾选。
- `403 {"error":"自助注册未开放，请联系管理员"}`：注册已关闭。
- `409 {"error":"用户名已存在，请换一个"}`：用户名冲突。
- `429`：注册入口限流，按 `Retry-After` 或响应体提示等待。

四种注册模式都必须支持：

| 模式 | 显示字段 | 提交字段 |
|---|---|---|
| `enabled` 且两项都 false | 用户名、密码 | `username`、`password` |
| 仅 `code_required` | 注册码、用户名、密码 | 加 `code` |
| 仅 `email_required` | 邮箱、邮件验证码、发送按钮、用户名、密码 | 加 `email`、`email_code` |
| 两项都 true | 上述全部 | 全部字段 |

## 5. 会话与安全回跳

回跳参数 `next` 只允许同源 `/console` 子树（含 `/console` 本身），并保留查询和片段（例如 `/console/wallet?order=abc#pay`）。以下情况一律回退到 `/console`：

- 非字符串、空串、不以 `/` 开头、以 `//` 开头；
- 含控制字符（`< 0x20`、`0x7f`）或反斜杠 `\`；
- 路径部分含 `//`、空路径段、`.`、`..`；
- 路径部分含大小写不敏感的 `%2e`、`%2f`、`%5c`、`%00`；
- 解析后不是同源、带用户名/密码，或路径不是 `/console` 且不以 `/console/` 开头；
- 其他同源路径，如 `/`、`/login`、`/keys`、`/api/...`。

通过校验后返回 `url.pathname + url.search + url.hash`，例如 `/console/wallet?order=abc#pay`。登录页用 `/login?next=<encodeURIComponent(next)>` 传递；注册页用 `/register?next=<encodeURIComponent(next)>`。

外部门面的 `login.js`、`register.js`、`landing.js` 必须共用同一套校验实现，不能各自写宽松规则。默认内置前端的 `web/src/redirect.ts` 采用同一规则。

## 6. 外部门面行为清单

实现一套外部门面时，逐项核对：

1. **首页 `/`**：只保留一个主入口。读取 `/api/auth/registration` 决定注册入口与管理员提示，读取 `/api/me` 决定主入口：
   - `/api/me` `200`：主入口显示“进入控制台”，指向安全 `next`（同源 `/console` 子树，保留查询和片段）；没有安全 `next` 时指向 `/console`；隐藏注册按钮和“联系课题组管理员开通账号”提示。
   - `/api/me` `401`：主入口显示“登录问渠”，指向 `/login`（有安全 `next` 时带上 `?next=`）。注册开放时显示“创建账号”并隐藏“首次使用，请联系课题组管理员开通账号”提示；注册关闭时隐藏注册按钮并显示该提示。
   - `/api/me` 网络错误或 `5xx`：显示“暂时无法确认登录状态”及具体错误和“重试”，不当作未登录，也不显示互相冲突的注册/管理员提示。
2. **语言偏好**：首页提供中英文切换；所有公开页面读取并写回 `localStorage['lingshu.prefs']` 的 `language`（`zh` / `en`），保留同一 JSON 中的 `currency`、`theme` 等其他字段，并同步 `<html lang>`（`zh-CN` / `en`）。已登录时切换同步 `PUT /api/me/preferences`；偏好延续到登录、注册、条款、隐私页和内置控制台（控制台使用同一个 `lingshu.prefs` 键）。英文文案在桌面和移动端不得溢出或遮挡。
3. **登录页 `/login`**：先 `/api/me` 判断是否跳过；`401` 显示表单；其他错误显示重试。提交时处理 `200`、`401`（含 `captcha`）、`428`（自动解题重试一次）、`429`（按 `Retry-After` 倒计时，不自动重试）、`403`、网络错误。登录成功后整页跳转安全 `next`。
4. **注册页 `/register`**：先 `/api/me` 判断是否跳过；读取注册方式和协议；协议读取失败时阻止提交并可重试；按四种模式显示/提交字段；发码前 PoW；处理 `428` 重签、`429` 倒计时；提交时带协议版本；协议过期 `400` 后重新拉取协议并让用户重新勾选；`201` 后整页跳转安全 `next`。
5. **条款页 `/terms`、`/privacy`**：读取 `/api/auth/legal`，纯文本原样展示；空文档提示未发布；错误可重试；沿用已保存的语言偏好。
6. **控制台**：`/console` 仍由内置 SPA 提供；控制台主色从 `/api/site-config` 或注入的 `lingshu-site-config` 读取 `primary_color`，图标使用 `logo_url`；外部门面模式下退出、改密、会话失效、未登录进入 `/console` 都整页跳 `/login`。
7. **网络失败**：`/api/me` 的网络错误和 `5xx` 不能按 `401` 处理；显示错误和重试入口。
8. **资源**：所有 CSS/JS 在 `/storefront/` 下且文件名带内容哈希；HTML 不引用外站脚本/样式/字体/图片；不注册 Service Worker。

## 7. 资源构建与缓存

运行时按请求路径直接映射文件，不要求固定的文件清单，也不要求提供 `manifest.json` 或全部九个图标。一个典型目录如下（图标和 `manifest.json` 按需提供）：

```text
dist/
  index.html
  login.html
  register.html
  terms.html
  privacy.html
  favicon.svg
  favicon-16x16.png
  favicon-32x32.png
  storefront/
    styles.<12位sha256>.css
    captcha.<12位sha256>.js
    common.<12位sha256>.js
    landing.<12位sha256>.js
    login.<12位sha256>.js
    register.<12位sha256>.js
    legal.<12位sha256>.js
    logo.svg
```

构建约定：

- CSS/JS 文件名必须包含 8 位以上十六进制内容哈希（建议 12 位），且哈希是文件内容 SHA-256 的前缀；HTML 引用必须指向带哈希的文件名。这样已发布页面可以长期缓存，切版本时旧哈希仍可访问。
- 图片、字体等非 CSS/JS 资源可以不带哈希（如 `/storefront/logo.svg`，Go 会返回 `no-cache`）；带哈希的图片同样会获得 immutable 缓存。
- 五个页面必须存在；站点图标只在实际请求且文件存在时返回，缺失返回 404。页面引用了不存在的图标或资源时，浏览器会拿到 404。
- `manifest.json` 不是运行时协议的一部分，Go 不读取它。构建脚本可以自己生成清单用于记录版本和哈希，但部署和审查不能依赖它。
- 目录内只放普通文件，不放符号链接、设备文件、FIFO 或 socket；路径不能含 `..`、`.`、空段、反斜杠、控制字符或 `%2e`/`%2f`/`%5c`/`%00`。
- 页面只引用包内存在的资源；`/storefront/` 引用必须与包内路径一致；HTML 遵守第 3 节 CSP（无内联脚本、无 `on*` 事件处理器、无外链资源）。

## 8. 可信包审查

公开仓库不再提供静态包验证器；运行时只负责 `os.Root` 文件隔离、CSP 和缓存头。构建方（例如问渠私有构建）可以保留自己的自检脚本，但公开规范不强制 `manifest.json`、九个图标或固定的资源命名。部署前按下面的清单核对产物：

1. 目录内只有普通文件：没有符号链接、设备文件、FIFO、socket；路径不含 `..`、`.`、空段、反斜杠、控制字符或 `%2e`/`%2f`/`%5c`/`%00`。
2. 五个页面齐全；HTML 引用的 `/storefront/` 资源都存在；CSS/JS 文件名中的哈希与文件内容 SHA-256 前缀一致。
3. HTML 无内联 `<script>`、无 `on*` 事件处理器、无 `<base>`/`<object>`/`<embed>`、无外链脚本/样式/图片/字体、无外站 meta refresh；脚本只来自 `/storefront/`。
4. 脚本无 `serviceWorker`、`importScripts`、`Worker`、`eval`/`new Function`、外链 `fetch`/`import`/`WebSocket`/`EventSource`/XHR；样式无 `@import`、外链 `url()`、`expression()`、`javascript:`；包内不存在 `sw.js`、`service-worker.js`、`workbox-*`。
5. 包内没有凭据、内网地址、外部统计脚本或 Service Worker；页面文案、图标、主色与部署环境变量一致。

可以用系统工具做基础核对：

```sh
find /path/to/storefront-dist -type l -print        # 应为空
find /path/to/storefront-dist ! -type f ! -type d -print
sha256sum /path/to/storefront-dist/storefront/*.js /path/to/storefront-dist/storefront/*.css
```

审查通过只说明包符合静态门面约束；部署前仍要核对 `LINGSHU_*` 环境变量、门面目录权限和目标主机。

## 9. 原子切换、保留旧哈希与回滚

门面目录在进程启动时通过 `os.Root` 打开，所以切换目录后需要重启 `lingshu.service` 才会生效。推荐流程：

1. 在源码目录构建新包并运行验证；把上一版已哈希资源带入新包，避免旧标签页请求旧哈希时 404：

   ```sh
   node scripts/build.mjs --carry /opt/lingshu/storefront/current
   ```

   如果门面源码自带私有自检脚本，在这里一起运行（公开仓库不提供静态包验证器）。
2. 复制到新的版本目录，例如 `/opt/lingshu/storefront/site-<构建哈希>`。目录内只放普通文件。
3. 用临时符号链接加 `mv -Tf` 原子替换 `current`：

   ```sh
   ln -s /opt/lingshu/storefront/site-<新版本> /opt/lingshu/storefront/current.next
   mv -Tf /opt/lingshu/storefront/current.next /opt/lingshu/storefront/current
   ```

   `LINGSHU_STOREFRONT_DIR=/opt/lingshu/storefront/current`。顶层 `current` 可以是符号链接（`os.OpenRoot` 启动时解析），但版本目录内部不允许任何符号链接。
4. 重启 `lingshu.service`，核对 `/healthz`、`/`、`/login`、站点图标、`/storefront/` 新哈希资源和 `/console`。
5. 回滚：把 `current` 原子指回上一版本目录并重启服务。确认新版本稳定前保留上一版本目录；旧哈希已带入新包时，切换后旧标签页的静态资源仍可访问。

## 10. 验证与回归

改动门面或品牌配置后至少核对：

- `go test ./...`（使用独立可丢弃的 PostgreSQL 测试库）与 `go vet ./...`。
- 前端 `npm --prefix web test`、`npm --prefix web run build`，并恢复 `web/dist/.gitkeep`。
- 默认内置门面：`/`、`/login`、`/register`、`/terms`、`/privacy`、`/console`、`/assets`、`/healthz`、`/api/site-config` 正常，登录回跳、已登录跳过、退出与改密保持原体验。
- 外部门面：上述公开页面/图标/资源返回正确内容与响应头；`/console` 仍为内置控制台；缺失资源、未知路径、目录、符号链接、穿越路径返回 404；未登录 `/console` 整页跳 `/login?next=...`；登录回跳保留查询与片段；非法 `next` 不跳出 `/console`；已登录访问 `/login`、`/register` 跳过；退出、改密、会话失效整页登录；`/api/me` 网络失败显示可重试错误；控制台主色与图标跟随部署配置。
- 外部门面的首页：`/api/me` `200` 和 `401` 都只有一个主入口；已登录主入口指向安全 `next` 或 `/console`；注册开放时没有“联系管理员开通账号”提示；`/api/me` 失败时可重试。
- 语言偏好：首页中英文切换写入 `lingshu.prefs` 并保留其他偏好字段，登录、注册、条款、隐私页和控制台延续同一语言；桌面和移动端英文布局无溢出。
- 人机验证：内置控制台与外部静态门面共用 `web/src/storefront/captcha.js`；发码前解题，登录 `401 captcha:true` 记住下次解题，`428` 重新取题只重试一次，`429` 按 `Retry-After` 倒计时；协议过期 `400` 重新拉取协议并让用户重新勾选。
- 路径守卫：外部门面模式下穿越路径、空段、点段和编码分隔符返回 404；`/api/*` 与 `/v1/*` 保持原 ServeMux 归一化行为（如 `/v1//messages` 重定向、`/v1/v1/*` 合并），默认内置模式不额外套路径守卫。
- 数据库测试只使用独立可丢弃库；不访问生产、不修改线上数据。
