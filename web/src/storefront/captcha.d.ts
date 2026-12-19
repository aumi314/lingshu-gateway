// 浏览器全局 window.LingshuCaptcha 的类型声明。
// captcha.js 是经典脚本（外部静态门面直接引入），内置控制台通过副作用导入加载。

export interface CaptchaProof {
  captcha_token: string
  captcha_nonce: string
}

export interface CaptchaChallenge {
  token?: string
  difficulty?: number
}

export interface CaptchaOptions {
  challengeUrl?: string
  request?: (path: string, body?: unknown) => Promise<unknown>
  fetch?: typeof fetch
  subtle?: SubtleCrypto
  batchSize?: number
}

export interface LingshuCaptchaModule {
  leadingZeroBits(buffer: ArrayBuffer): number
  solveChallenge(token: string, difficulty: number, options?: CaptchaOptions): Promise<string>
  fetchChallenge(options?: CaptchaOptions): Promise<CaptchaChallenge>
  solveCaptcha(options?: CaptchaOptions): Promise<CaptchaProof>
}

declare global {
  var LingshuCaptcha: LingshuCaptchaModule | undefined
  interface Window {
    LingshuCaptcha: LingshuCaptchaModule
  }
}

export {}
