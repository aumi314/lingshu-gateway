export function leadingZeroBits(buffer: ArrayBuffer): number

export function solveChallenge(
  token: string,
  difficulty: number,
  options?: { batchSize?: number; subtle?: SubtleCrypto },
): Promise<string>

export function fetchChallenge(options?: {
  challengeUrl?: string
  request?: (path: string, body?: unknown) => Promise<unknown>
  fetch?: typeof fetch
}): Promise<{ token?: string; difficulty?: number }>

export function solveCaptcha(options?: {
  challengeUrl?: string
  request?: (path: string, body?: unknown) => Promise<unknown>
  fetch?: typeof fetch
  batchSize?: number
}): Promise<{ captcha_token: string; captcha_nonce: string }>
