// 登录用的人机验证：直接复用公开的官方浏览器模块 scripts/storefront/captcha.js，
// 与外部静态门面共用同一份工作量证明实现。

import { post } from './api'
import '../../scripts/storefront/captcha.js'

type CaptchaModule = {
  solveCaptcha(options?: {
    request?: (path: string, body?: unknown) => Promise<unknown>
  }): Promise<{ captcha_token: string; captcha_nonce: string }>
}

export async function solveCaptcha(): Promise<{ captcha_token: string; captcha_nonce: string }> {
  const captcha = (globalThis as { LingshuCaptcha?: CaptchaModule }).LingshuCaptcha
  if (!captcha) throw new Error('人机验证模块没有加载')
  return captcha.solveCaptcha({ request: (path, body) => post(path, body) })
}
