import assert from 'node:assert/strict'
import crypto from 'node:crypto'
import test from 'node:test'
import './captcha.js'

const captcha = globalThis.LingshuCaptcha
const { leadingZeroBits, solveChallenge, solveCaptcha } = captcha

test('exposes the browser global', () => {
  assert.equal(typeof captcha, 'object')
  assert.equal(typeof captcha.fetchChallenge, 'function')
  assert.equal(typeof captcha.solveCaptcha, 'function')
})

function sha256(text) {
  return crypto.createHash('sha256').update(text).digest()
}

test('leadingZeroBits counts zero bits at the start of a digest', () => {
  assert.equal(leadingZeroBits(new Uint8Array([0xba, 0x78]).buffer), 0)
  assert.equal(leadingZeroBits(new Uint8Array([0x40, 0x00]).buffer), 1)
  assert.equal(leadingZeroBits(new Uint8Array([0x00, 0x0f]).buffer), 12)
  assert.equal(leadingZeroBits(new Uint8Array([0x00, 0x00, 0x01]).buffer), 23)
})

test('solveChallenge returns 0 when difficulty is 0', async () => {
  assert.equal(await solveChallenge('token', 0), '0')
})

test('solveChallenge finds a nonce whose digest has the requested leading zero bits', async () => {
  const nonce = await solveChallenge('test-token', 8, { batchSize: 64 })
  assert.match(nonce, /^\d{1,20}$/)
  const digest = sha256(`test-token:${nonce}`)
  assert.ok(leadingZeroBits(digest) >= 8, `nonce ${nonce} does not satisfy difficulty 8`)
})

test('solveCaptcha uses the challenge response and returns the proof fields', async () => {
  const proof = await solveCaptcha({
    request: async (path, body) => {
      assert.equal(path, '/api/auth/challenge')
      assert.deepEqual(body, {})
      return { token: 'challenge-token', difficulty: 6 }
    },
    batchSize: 32,
  })
  assert.equal(proof.captcha_token, 'challenge-token')
  assert.ok(leadingZeroBits(sha256(`challenge-token:${proof.captcha_nonce}`)) >= 6)
})

test('solveCaptcha rejects a malformed challenge response', async () => {
  await assert.rejects(
    () => solveCaptcha({ request: async () => ({ difficulty: 4 }) }),
    /人机验证服务返回异常/,
  )
})
