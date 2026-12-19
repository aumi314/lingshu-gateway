// 登录后的安全回跳：只允许同源 /console 子树，保留查询和片段，防止开放重定向。
export function safeNext(
  raw: string | null | undefined,
  origin = typeof window !== 'undefined' ? window.location.origin : 'http://localhost',
  fallback = '/console',
): string {
  if (typeof raw !== 'string') return fallback
  const value = raw.trim()
  if (!value || !value.startsWith('/') || value.startsWith('//')) return fallback
  for (let i = 0; i < value.length; i++) {
    const code = value.charCodeAt(i)
    if (code < 0x20 || code === 0x7f || value[i] === '\\') return fallback
  }
  const pathPart = value.split(/[?#]/, 1)[0]
  if (!pathPart || pathPart.startsWith('//') || pathPart.includes('//')) return fallback
  const lower = pathPart.toLowerCase()
  if (lower.includes('%2e') || lower.includes('%2f') || lower.includes('%5c') || lower.includes('%00')) return fallback
  const trimmedPath = pathPart.endsWith('/') ? pathPart.slice(0, -1) : pathPart
  if (trimmedPath.slice(1).split('/').some((seg) => seg === '' || seg === '.' || seg === '..')) return fallback
  let url: URL
  try {
    url = new URL(value, origin)
  } catch {
    return fallback
  }
  if (url.origin !== origin || url.username !== '' || url.password !== '') return fallback
  if (url.pathname !== '/console' && !url.pathname.startsWith('/console/')) return fallback
  return url.pathname + url.search + url.hash
}

export function loginPath(next: string): string {
  return `/login?next=${encodeURIComponent(next)}`
}
