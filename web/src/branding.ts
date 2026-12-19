// 公开站点品牌配置：优先同步读取服务端直出到 index.html 的 JSON，避免首屏闪现默认品牌。
export type SiteBranding = {
  site_name: string
  site_english_name: string
  primary_color: string
  logo_url: string
}

export const DEFAULT_BRANDING: SiteBranding = {
  site_name: '灵枢',
  site_english_name: 'Lingshu',
  primary_color: '#4d6bfe',
  logo_url: '',
}

const colorPattern = /^#[0-9a-fA-F]{6}$/

function normalizeLogoURL(raw: unknown): string {
  const value = typeof raw === 'string' ? raw.trim() : ''
  if (!value || !value.startsWith('/') || value.startsWith('//') || value.includes('\\')) return ''
  if (/[\x00-\x1f\x7f\s]/.test(value)) return ''
  if (/[?#]/.test(value)) return ''
  const lower = value.toLowerCase()
  if (lower.includes('%2e') || lower.includes('%2f') || lower.includes('%5c') || lower.includes('%00')) return ''
  if (value.slice(1).split('/').some((seg) => seg === '' || seg === '.' || seg === '..')) return ''
  return value
}

export function normalizeBranding(raw?: Partial<SiteBranding> | null): SiteBranding {
  const siteName = (raw?.site_name ?? '').trim()
  const englishName = (raw?.site_english_name ?? '').trim()
  const color = (raw?.primary_color ?? '').trim()
  return {
    site_name: siteName || (englishName ? '' : DEFAULT_BRANDING.site_name),
    site_english_name: englishName || (siteName ? '' : DEFAULT_BRANDING.site_english_name),
    primary_color: colorPattern.test(color) ? color.toLowerCase() : DEFAULT_BRANDING.primary_color,
    logo_url: normalizeLogoURL(raw?.logo_url),
  }
}

export function readInitialBranding(): SiteBranding {
  if (typeof document === 'undefined') return DEFAULT_BRANDING
  const el = document.getElementById('lingshu-site-config')
  if (!el?.textContent) return DEFAULT_BRANDING
  try {
    return normalizeBranding(JSON.parse(el.textContent) as Partial<SiteBranding>)
  } catch {
    return DEFAULT_BRANDING
  }
}

export function readExternalStorefront(): boolean {
  if (typeof document === 'undefined') return false
  const el = document.getElementById('lingshu-runtime')
  if (!el?.textContent) return false
  try {
    return (JSON.parse(el.textContent) as { external_storefront?: unknown }).external_storefront === true
  } catch {
    return false
  }
}

export function brandTitle(b: SiteBranding): string {
  if (b.site_name && b.site_english_name && b.site_name.toLowerCase() !== b.site_english_name.toLowerCase()) {
    return `${b.site_name} ${b.site_english_name}`
  }
  return b.site_name || b.site_english_name || '灵枢 Lingshu'
}
