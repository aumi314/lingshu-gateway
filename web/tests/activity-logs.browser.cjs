// 在可解析 playwright 且已安装 Chromium 的 Node 环境运行。
const { chromium } = require('playwright')
const assert = require('node:assert/strict')
const { spawn } = require('node:child_process')
// 端口用 2 万段：本机 Windows 动态端口范围是 1024–15000，镜像网络下 51xx 会被随机占用
const path = require('node:path')
const fs = require('node:fs')

;(async () => {
  const server = spawn(process.execPath, [path.join(__dirname, '../node_modules/vite/bin/vite.js'), '--host', '127.0.0.1', '--port', '25181', '--strictPort'], { cwd: path.join(__dirname, '..'), stdio: 'ignore' })
  const browser = await chromium.launch({ headless: true })
  try {
    for (let i = 0; i < 100; i++) {
      try { if ((await fetch('http://127.0.0.1:25181')).ok) break } catch {}
      await new Promise((resolve) => setTimeout(resolve, 50))
    }
    for (const admin of [true, false]) {
      const en = !admin
      const text = (zh, english) => en ? english : zh
      const page = await browser.newPage({ viewport: admin ? { width: 1440, height: 1050 } : { width: 390, height: 844 } })
      const user = { id: 2, username: 'member-fixture', role: admin ? 'admin' : 'user', balance: '8', preferences: { language: en ? 'en' : 'zh', theme: 'dark' }, enabled: true, user_group_ids: [], created_at: new Date().toISOString() }
      const common = { id: 1, user_id: 2, username: user.username, created_at: new Date().toISOString(), status: 'success', operator: '', note: '' }
      const request = { ...common, type: 'request', event_key: 'request:1', request_id: 'req-fixture', key_name: 'fixture-key', model: 'fixture-model', upstream_model: admin ? 'upstream-fixture' : '', channel_name: admin ? 'fixture-channel' : '', group_name: 'fixture-group', group_ratio: '1', protocol: 'chat', stream: false, error: '', http_status: 200, input_tokens: 100, cache_read_tokens: 0, cache_write_tokens: 0, output_tokens: 20, reasoning_tokens: 0, cost: '0.25', balance_delta: '-0.25', attempts: 1, first_byte_ms: 100, first_content_ms: 0, cache_status: 'miss', cancel_reason: '', total_ms: 200, input_price: '1', output_price: '2', price_rule: '', client_ip: '203.0.113.9' }
      // 流式：输入 100 + 缓存读 300 → 命中 75%；可见输出 200 − 推理 100 ÷（3.7s − 1.7s）→ 50 tok/s
      // 耗时拆分：读体 0.6s，0.7s 时发给上游 → 网关处理 0.1s、首字 1.0s、首内容 1.2s、转发 3.0s
      const streamed = { ...request, id: 3, event_key: 'request:3', request_id: 'req-stream', model: 'stream-model', stream: true, cache_read_tokens: 300, output_tokens: 200, reasoning_tokens: 100, first_byte_ms: 1700, first_content_ms: 1900, cache_status: 'hit', attempt_trace: admin ? [{ attempt: 1, channel_id: 9, channel_name: 'backup-channel', channel_key_id: 21, start_ms: 650, duration_ms: 40, http_status: 429, outcome: 'retry_key', reason: 'HTTP 429 rate limited' }, { attempt: 2, channel_id: 7, channel_name: 'fixture-channel', channel_key_id: 22, start_ms: 700, first_content_ms: 1900, duration_ms: 3000, http_status: 200, outcome: 'success' }] : undefined, total_ms: 3700, read_ms: 600, upstream_start_ms: 700, reasoning_effort: 'high' }
      // 上游攒好整段一次发出：首字后 0.05s 就结束，测不出速度
      const burst = { ...request, id: 4, event_key: 'request:4', request_id: 'req-burst', model: 'burst-model', stream: true, output_tokens: 300, first_byte_ms: 2000, total_ms: 2050 }
      const op = { created_at: common.created_at, user_id: 2, target_id: '2', target_name: 'member-fixture', note: '' }
      const topup = { ...op, id: 1, actor_id: null, actor: '', action: 'topup.credit', target_type: 'balance', changes: [{ field: 'balance', from: '5', to: '6' }], note: '在线充值 · epay', amount: '1', order: { id: 'order-fixture', provider: 'epay', method: 'alipay', currency: 'CNY', amount: '6.70', tax: '0.00', total: '6.70', completed_at: common.created_at, status: 'success' } }
      // 发起充值：订单状态实时显示（这里还没付款）
      const topupStart = { ...op, id: 5, actor_id: 2, actor: 'member-fixture', action: 'topup.create', target_type: 'topup', target_id: 'order-pending-fixture', target_name: 'order-pending-fixture', changes: [{ field: 'credit_usd', to: '2' }, { field: 'pay_amount', to: '13.4 CNY' }, { field: 'provider', to: 'epay' }, { field: 'method', to: 'alipay' }], order: { id: 'order-pending-fixture', provider: 'epay', method: 'alipay', currency: 'CNY', amount: '13.40', tax: '0', total: '0', completed_at: null, status: 'pending' } }
      const adjustment = { ...op, id: 2, actor_id: 1, actor: 'admin-fixture', action: 'balance.adjust', target_type: 'balance', changes: [{ field: 'balance', from: '6', to: '5.5' }], note: 'manual fixture', amount: '-0.5' }
      const channelOp = { ...op, id: 3, actor_id: 1, actor: 'admin-fixture', user_id: null, action: 'channel.update', target_type: 'channel', target_id: '7', target_name: 'channel-fixture', changes: [{ field: 'api_key', secret: true }, { field: 'enabled', from: true, to: false }] }
      const summary = { requests: 2, success_requests: 2, failed: 0, cost: '0.5', input_tokens: 500, cache_read_tokens: 300, cache_known_requests: 2, cache_known_read_tokens: 300, cache_known_input_tokens: 500, output_tokens: 220, topup_total: '1', adjustment_net: '-0.5', peak_rpm: 3, peak_rpm_at: '2026-11-07T04:00:00Z', peak_tpm: 12345, peak_tpm_at: '2026-11-07T04:05:00Z', median_first_token_ms: 1500, median_first_content_ms: 1500, median_total_ms: 9200 }
      let hold = false
      let fail = false
      let emptyBalance = false
      const delayed = []
      const queries = []
      await page.route('**/api/**', async (route) => {
        const url = new URL(route.request().url())
        const json = (body, status = 200) => route.fulfill({ json: body, status })
        if (url.pathname === '/api/me') return json({ user, cny_per_usd: '6.7' })
        if (url.pathname === '/api/admin/users') return json([user])
        if (url.pathname === '/api/admin/channels') return json([{ id: 7, name: 'fixture-channel' }])
        if (!url.pathname.endsWith('/logs')) return json({})
        queries.push(url.searchParams)
        if (fail) return json({ error: 'fixture load error' }, 500)
        const type = url.searchParams.get('type')
        const logs = type === 'request' ? [request, streamed, burst] : type === 'operation' && !emptyBalance ? [topupStart, topup, adjustment, ...(admin ? [channelOp] : [])] : []
        const body = { logs, total: logs.length, summary, models: ['fixture-model', 'stream-model'] }
        if (hold && type === 'request') delayed.push(() => json(body))
        else return json(body)
      })
      const tab = (zh, english) => page.getByRole('tab', { name: text(zh, english), exact: true }).click()
      const base = `http://127.0.0.1:25181/console/${admin ? 'admin/' : ''}logs`

      // 默认是调用日志：只请求调用，列里直接能看到分组、缓存率、首字和速度
      await page.goto(base)
      await page.getByText('fixture-model', { exact: true }).waitFor()
      assert.equal(queries.at(-1).get('type'), 'request')
      await page.getByText('fixture-group', { exact: true }).first().waitFor()
      await page.getByText('1.0s · 50 tok/s', { exact: true }).waitFor()
      await page.getByText(text('总耗时 3.7s · 读体 0.6s', 'Total 3.7s · upload 0.6s'), { exact: true }).waitFor()
      assert.equal(await page.getByText(text(/读体/, /upload/)).count(), 1) // 读体不到 0.5 秒（旧日志为 0）不提示
      await page.getByText(text('Chat · 流式 · high', 'Chat · stream · high'), { exact: true }).waitFor()
      await page.getByText(text('Chat · 非流式', 'Chat · non-stream'), { exact: true }).first().waitFor()
      // 表格比屏幕宽时只在表格内左右滑，页面本身不能被撑宽
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1))
      await page.getByText('2.0s', { exact: true }).waitFor()
      assert.equal(await page.getByText(/tok\/s/).count(), 1)
      await page.getByText(text('缓存 75%', 'Cache 75%'), { exact: true }).waitFor()
      await page.getByText(text('缓存 0%', 'Cache 0%'), { exact: true }).first().waitFor()
      await page.getByText('60%', { exact: true }).waitFor() // 汇总卡片：缓存读 300 ÷ 输入 500
      // 负载与响应：峰值 RPM / TPM、首字 · 总耗时中位数
      await page.getByText('3 / 12.3K', { exact: true }).waitFor()
      await page.getByText('1.5s · 9.2s', { exact: true }).waitFor()
      // 快捷时间段：默认近 7 天高亮；点“今日”后按今天查询，再点回近 7 天
      const seg = (zh, english) => page.locator('.ant-segmented-item').filter({ hasText: text(zh, english) })
      assert.ok(await seg('近 7 天', 'Last 7 days').evaluate((el) => el.classList.contains('ant-segmented-item-selected')))
      await seg('今日', 'Today').click()
      for (let i = 0; i < 100 && new Date(queries.at(-1).get('from')).getTime() !== new Date(new Date().setHours(0, 0, 0, 0)).getTime(); i++) await page.waitForTimeout(30)
      assert.equal(new Date(queries.at(-1).get('from')).getTime(), new Date(new Date().setHours(0, 0, 0, 0)).getTime())
      await page.locator('.ant-segmented-item-selected').filter({ hasText: text('今日', 'Today') }).waitFor() // 选中样式在滑块动画结束后才加上
      await seg('近 7 天', 'Last 7 days').click()
      await page.getByText('fixture-model', { exact: true }).waitFor()
      await page.getByText('fixture-model', { exact: true }).click()
      await page.getByText('req-fixture', { exact: true }).waitFor()
      await page.locator('.ant-drawer').getByText('203.0.113.9', { exact: true }).waitFor()
      if (!admin) assert.equal(await page.getByText('fixture-channel', { exact: true }).count(), 0)
      await page.locator('.ant-drawer').getByText('100 ms / 200 ms', { exact: true }).waitFor() // 旧日志：按旧口径显示
      await page.locator('.ant-drawer-close').click()
      await page.getByText('stream-model', { exact: true }).click()
      const drawer = page.locator('.ant-drawer')
      for (const [label, value] of [['读体', '0.60s'], ['网关处理', '0.10s'], ['首字', '1.00s'], ['首内容', '1.20s'], ['转发', '3.00s'], ['总耗时', '3.70s']]) {
        if (!en) assert.ok((await drawer.locator('tr').filter({ has: page.getByText(label, { exact: true }) }).innerText()).includes(value), label)
      }
      if (admin) {
        await drawer.getByText('尝试轨迹', { exact: true }).waitFor()
        await drawer.getByText(/backup-channel/).waitFor()
      }
      await page.locator('.ant-drawer-close').click()

      // 刷新：按钮在状态筛选右边；带筛选刷新保留筛选和页码，只发一次请求
      // antd 给两个汉字的按钮文字中间插空格，可访问名是“刷 新”
      await page.locator('.ant-drawer-mask').waitFor({ state: 'hidden' })
      const refresh = page.getByRole('button', { name: en ? /Refresh/ : /刷\s*新/ })
      await refresh.waitFor()
      const statusSelect = page.locator('.ant-select').filter({ has: page.getByText(text('全部状态', 'All statuses'), { exact: true }) })
      // 窄屏时筛选行会换行，用 DOM 顺序判断按钮就跟在状态筛选后面
      assert.equal(await statusSelect.evaluate((el) => el.nextElementSibling?.tagName), 'BUTTON', '刷新按钮要紧跟在状态筛选后面')
      if (admin) {
        const channelSelect = page.locator('.ant-select').filter({ has: page.getByText('全部渠道', { exact: true }) })
        await channelSelect.locator('input[role="combobox"]').click()
        await page.locator('.ant-select-dropdown:visible .ant-select-item-option-content').filter({ hasText: 'fixture-channel' }).click()
        await page.keyboard.press('Escape')
        for (let i = 0; i < 100 && queries.at(-1).get('channel_id') !== '7'; i++) await page.waitForTimeout(30)
        assert.equal(queries.at(-1).get('channel_id'), '7')
      }
      const modelSelect = page.locator('.ant-select').filter({ has: page.getByText(text('全部模型', 'All models'), { exact: true }) })
      await modelSelect.locator('input[role="combobox"]').click()
      await page.locator('.ant-select-dropdown:visible .ant-select-item-option-content').filter({ hasText: 'fixture-model' }).click()
      await page.keyboard.press('Escape')
      await statusSelect.locator('input[role="combobox"]').click()
      await page.locator('.ant-select-dropdown:visible .ant-select-item-option-content').filter({ hasText: text('成功', 'Success') }).click()
      await page.keyboard.press('Escape')
      for (let i = 0; i < 100 && queries.at(-1).get('status') !== 'success'; i++) await page.waitForTimeout(30)
      assert.equal(queries.at(-1).get('status'), 'success')
      assert.equal(queries.at(-1).get('model'), 'fixture-model')
      const before = queries.length
      const last = queries.at(-1)
      await refresh.click()
      for (let i = 0; i < 100 && queries.length !== before + 1; i++) await page.waitForTimeout(30)
      assert.equal(queries.length, before + 1, '刷新只发一次请求')
      const now = queries.at(-1)
      assert.equal(now.get('status'), 'success', '刷新保留状态筛选')
      assert.equal(now.get('model'), 'fixture-model', '刷新保留模型筛选')
      if (admin) assert.equal(now.get('channel_id'), '7', '刷新保留渠道筛选')
      assert.equal(now.get('from'), last.get('from'), '刷新保留时间范围')
      assert.equal(now.get('to'), last.get('to'), '刷新保留时间范围')
      assert.equal(now.get('page'), last.get('page'), '刷新保留页码')
      await page.getByText('fixture-model', { exact: true }).first().waitFor()

      // 操作日志：充值到账记为系统；余额类显示金额；改渠道 key 只显示“已更换”
      await tab('操作日志', 'Operation logs')
      await page.getByText(text('额度调整', 'Balance adjustment'), { exact: true }).waitFor()
      assert.equal(queries.at(-1).get('type'), 'operation')
      assert.equal(new URL(page.url()).searchParams.get('tab'), 'operations')
      await page.getByText(text('系统', 'System'), { exact: true }).waitFor()
      await page.getByText('admin-fixture', { exact: true }).first().waitFor()
      if (admin) {
        await page.getByText(text('修改渠道', 'Update Channel'), { exact: true }).waitFor()
        await page.getByText(text('API key 已更换；状态 启用 → 停用', 'API key Changed；Status Enabled → Disabled'), { exact: true }).waitFor()
      } else assert.equal(await page.getByText('channel-fixture', { exact: true }).count(), 0)
      await page.getByRole('table').getByText(text('充值到账', 'Top-up credited'), { exact: true }).click()
      await page.getByText('order-fixture', { exact: true }).waitFor()
      await page.getByText('6.70 CNY', { exact: true }).first().waitFor()
      await page.locator('.ant-drawer-close:visible').click()
      // 按对象类型筛选
      await page.getByRole('combobox').last().click()
      // 成员只列与自己有关的对象类型
      await page.locator('.ant-select-dropdown:visible').getByText(admin ? '渠道' : 'Key', { exact: true }).click()
      await page.waitForTimeout(100)
      assert.equal(queries.at(-1).get('target'), admin ? 'channel' : 'api_key')

      // 充值并入操作日志：只有两个标签；发起充值显示应付和实时订单状态，详情里有订单状态
      assert.equal(await page.getByRole('tab').count(), 2)
      await page.getByText(text('发起充值', 'Top-up started'), { exact: true }).waitFor()
      await page.getByText(text(/应付 13\.4 CNY · EPay/, /to pay 13\.4 CNY · EPay/)).first().waitFor()
      await page.getByRole('table').getByText(text('待付款', 'Pending'), { exact: true }).click()
      await page.locator('.ant-drawer').getByText('order-pending-fixture', { exact: true }).first().waitFor()
      assert.equal(await page.locator('.ant-drawer').getByText(text('实际支付合计', 'Total paid')).count(), 0) // 未付款不显示实付
      await page.locator('.ant-drawer-close:visible').click()
      // 刷新保留标签；旧的充值订单链接落到操作日志
      await page.goto(base + '?tab=orders')
      await page.getByText(text('额度调整', 'Balance adjustment'), { exact: true }).waitFor()
      await page.reload()
      await page.getByText(text('额度调整', 'Balance adjustment'), { exact: true }).waitFor()

      // 慢响应不能覆盖后切换的标签
      hold = true
      await tab('调用日志', 'Call logs')
      for (let i = 0; i < 100 && delayed.length === 0; i++) await page.waitForTimeout(20) // 等请求被拦下，机器忙时 100ms 不够
      assert.ok(delayed.length > 0)
      await tab('操作日志', 'Operation logs')
      await page.getByText(text('额度调整', 'Balance adjustment'), { exact: true }).waitFor()
      for (const release of delayed) await release()
      await page.waitForTimeout(100)
      assert.equal(await page.getByText('fixture-model', { exact: true }).count(), 0)
      hold = false

      // 失败和空状态
      fail = true
      await tab('调用日志', 'Call logs')
      await page.getByText('fixture load error', { exact: true }).waitFor()
      fail = false
      emptyBalance = true
      await tab('操作日志', 'Operation logs')
      await page.getByText(text('这段时间没有操作记录', 'No operations in this period'), { exact: true }).waitFor()
      emptyBalance = false
      if (process.env.ACTIVITY_SCREENSHOT_DIR) {
        fs.mkdirSync(process.env.ACTIVITY_SCREENSHOT_DIR, { recursive: true })
        await tab('调用日志', 'Call logs')
        await page.getByText('stream-model', { exact: true }).waitFor()
        await page.getByRole('heading', { name: text('全站日志', 'Account logs'), exact: true }).click()
        await page.locator('.ant-table-content').evaluate((element) => { element.scrollLeft = 0 })
        await page.screenshot({ path: path.join(process.env.ACTIVITY_SCREENSHOT_DIR, admin ? 'admin.png' : 'member.png'), fullPage: true })
        await tab('操作日志', 'Operation logs')
        await page.getByText(text('额度调整', 'Balance adjustment'), { exact: true }).waitFor()
        await page.waitForTimeout(400)
        await page.screenshot({ path: path.join(process.env.ACTIVITY_SCREENSHOT_DIR, admin ? 'admin-ops.png' : 'member-ops.png'), fullPage: true })
      }
      await page.close()
    }
    console.log('PASS: peak RPM/TPM and median response cards, quick date ranges next to the picker, refresh button next to the status filter keeping filters and page, admin/member call/operation tabs, cache rate, first token and speed, operation labels and secret masking, system actor, target filter, details, order currency, tab in URL, top-up orders merged into operations with live status, empty/error states, delayed responses, Chinese/English, mobile')
  } finally { await browser.close(); server.kill() }
})().catch((error) => { console.error(error); process.exitCode = 1 })
