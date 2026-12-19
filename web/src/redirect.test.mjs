import assert from 'node:assert/strict'
import test from 'node:test'
import { loginPath, safeNext } from './redirect.ts'

const origin = 'https://gateway.example'

test('safeNext keeps console paths with query and fragment', () => {
  assert.equal(safeNext('/console', origin), '/console')
  assert.equal(safeNext('/console/wallet?order=abc#frag', origin), '/console/wallet?order=abc#frag')
  assert.equal(safeNext('/console/', origin), '/console/')
})

test('safeNext falls back for other origins, paths, and unsafe forms', () => {
  for (const raw of [
    '',
    null,
    undefined,
    'https://evil.example/console',
    '//evil.example/console',
    '/\\evil.example/console',
    '/console\\..\\admin',
    '/console/../admin',
    '/console/%2e%2e/admin',
    '/console/%2E%2E/admin',
    '/console/%2fadmin',
    '/console/%5cadmin',
    '/console/%00',
    '/console//admin',
    '/console/./wallet',
    '/console\r\nLocation: https://evil.example',
    '/login?next=/console',
    '/admin',
    '/consoleevil',
    'javascript:alert(1)',
  ]) {
    assert.equal(safeNext(raw, origin), '/console', `raw=${String(raw)}`)
  }
})

test('safeNext rejects userinfo and preserves allowed query encoding', () => {
  assert.equal(safeNext('/console?user=a%40b.com#x', origin), '/console?user=a%40b.com#x')
  assert.equal(safeNext('/console?next=%2Fconsole', origin), '/console?next=%2Fconsole')
  assert.equal(safeNext('/console?user=https://evil.example', origin), '/console?user=https://evil.example')
  assert.equal(safeNext('https://user:pass@gateway.example/console', origin), '/console')
})

test('loginPath encodes the next target', () => {
  assert.equal(loginPath('/console/wallet?order=a&x=1#frag'), '/login?next=%2Fconsole%2Fwallet%3Forder%3Da%26x%3D1%23frag')
})
