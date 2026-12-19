/*
 * 灵枢官方人机验证浏览器模块（工作量证明）。
 *
 * 服务端 POST /api/auth/challenge 返回 { token, difficulty }。客户端找一个十进制 nonce（长度不超过 20），
 * 使 SHA-256(token + ":" + nonce) 的二进制前 difficulty 位全部为 0。题目 5 分钟内有效，只能用一次。
 *
 * 外部静态门面直接引入，无需构建：
 *   <script src="/storefront/captcha.<hash>.js" defer></script>
 *   const proof = await window.LingshuCaptcha.solveCaptcha()
 *   // => { captcha_token, captcha_nonce }
 *
 * 也可以传入页面自己的请求函数（复用 ApiError / Retry-After 解析）：
 *   await window.LingshuCaptcha.solveCaptcha({ request: (url, body) => post(url, body) })
 *
 * 内置控制台 web/src/captcha.ts 直接引用本文件，两边共用同一份算法实现。
 */
(function (root, factory) {
  if (typeof module === 'object' && module.exports) {
    module.exports = factory(root)
  } else {
    root.LingshuCaptcha = factory(root)
  }
})(typeof globalThis !== 'undefined' ? globalThis : this, function (root) {
  'use strict'

  var encoder = new TextEncoder()
  var DEFAULT_CHALLENGE_URL = '/api/auth/challenge'
  var DEFAULT_BATCH_SIZE = 500

  // 一个 SHA-256 摘要二进制前缀里连续 0 的位数。
  function leadingZeroBits(buffer) {
    var bytes = new Uint8Array(buffer)
    var count = 0
    for (var i = 0; i < bytes.length; i++) {
      if (bytes[i] !== 0) return count + Math.clz32(bytes[i]) - 24
      count += 8
    }
    return count
  }

  // 纯算法：给定题目 token 和难度 difficulty，返回满足条件的十进制 nonce 字符串。
  // 按批并发计算（默认每批 500 个），比逐个 await 快，也不会长时间阻塞页面。
  async function solveChallenge(token, difficulty, options) {
    var opts = options || {}
    var level = Number(difficulty) || 0
    if (!(level > 0)) return '0'
    var subtle = opts.subtle || (root.crypto && root.crypto.subtle)
    if (!subtle) throw new Error('当前浏览器环境不支持人机验证，请使用 HTTPS 打开')
    var batch = Number(opts.batchSize) > 0 ? Math.floor(Number(opts.batchSize)) : DEFAULT_BATCH_SIZE
    var text = String(token)
    for (var start = 0; ; start += batch) {
      var jobs = []
      for (var i = 0; i < batch; i++) {
        jobs.push(subtle.digest('SHA-256', encoder.encode(text + ':' + (start + i))))
      }
      var sums = await Promise.all(jobs)
      for (var k = 0; k < sums.length; k++) {
        if (leadingZeroBits(sums[k]) >= level) return String(start + k)
      }
    }
  }

  // 取一道新题。options.request 可传入页面自己的请求函数，否则用 fetch 直接请求 /api/auth/challenge。
  async function fetchChallenge(options) {
    var opts = options || {}
    var url = opts.challengeUrl || DEFAULT_CHALLENGE_URL
    if (typeof opts.request === 'function') {
      return opts.request(url, {})
    }
    var fetchFn = opts.fetch || (typeof fetch === 'function' ? fetch : null)
    if (!fetchFn) throw new Error('当前环境不支持 fetch')
    var resp = await fetchFn(url, {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json' },
      body: '{}',
    })
    var text = ''
    try {
      text = await resp.text()
    } catch (e) {
      text = ''
    }
    var data
    try {
      data = text ? JSON.parse(text) : undefined
    } catch (e) {
      data = undefined
    }
    if (!resp.ok) {
      var err = new Error((data && typeof data.error === 'string' && data.error) || '请求失败（HTTP ' + resp.status + '）')
      err.status = resp.status
      err.data = data
      var retryAfter = Number(resp.headers && resp.headers.get ? resp.headers.get('Retry-After') : 0)
      err.retryAfter = isFinite(retryAfter) && retryAfter > 0 ? Math.ceil(retryAfter) : 0
      throw err
    }
    return data
  }

  // 取题并解题，返回登录/发码接口需要的 { captcha_token, captcha_nonce }。
  async function solveCaptcha(options) {
    var challenge = await fetchChallenge(options)
    var token = challenge && typeof challenge.token === 'string' ? challenge.token : ''
    if (!token) throw new Error('人机验证服务返回异常，请稍后重试')
    var difficulty = Number(challenge && challenge.difficulty)
    if (!isFinite(difficulty) || difficulty < 0) difficulty = 0
    var nonce = await solveChallenge(token, difficulty, options)
    return { captcha_token: token, captcha_nonce: nonce }
  }

  return {
    leadingZeroBits: leadingZeroBits,
    solveChallenge: solveChallenge,
    fetchChallenge: fetchChallenge,
    solveCaptcha: solveCaptcha,
  }
})
