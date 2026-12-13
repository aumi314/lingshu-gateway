// 公开站点品牌配置：优先同步读取服务端直出到 index.html 的 JSON，避免首屏闪现默认品牌。
export type BrandingPreset = 'default' | 'academic-split'
export type LogoStyle = 'lingshu' | 'wenqu'

export type SiteBranding = {
  site_name: string
  site_english_name: string
  mail_from_name: string
  preset: BrandingPreset
  logo_style: LogoStyle
  login_title: string
  login_subtitle: string
  login_slogan: string
  account_label: string
  account_placeholder: string
  login_footer: string
}

export const DEFAULT_BRANDING: SiteBranding = {
  site_name: '灵枢',
  site_english_name: 'Lingshu',
  mail_from_name: '',
  preset: 'default',
  logo_style: 'lingshu',
  login_title: '',
  login_subtitle: '',
  login_slogan: '',
  account_label: '',
  account_placeholder: '',
  login_footer: '',
}

export const WENQU_PRESET: SiteBranding = {
  site_name: '问渠',
  site_english_name: 'Wenqu',
  mail_from_name: 'Wenqu',
  preset: 'academic-split',
  logo_style: 'wenqu',
  login_title: '登录问渠',
  login_subtitle: '课题组及校内教师的科研智能支撑平台',
  login_slogan: '问渠那得清如许\n为有源头活水来',
  account_label: '工号 / 邮箱',
  account_placeholder: 'name@university.edu.cn',
  login_footer: '首次使用，请联系课题组管理员开通账号',
}

export function normalizeBranding(raw?: Partial<SiteBranding> | null): SiteBranding {
  const preset: BrandingPreset = raw?.preset === 'academic-split' ? 'academic-split' : 'default'
  const logo_style: LogoStyle = raw?.logo_style === 'wenqu' ? 'wenqu' : 'lingshu'
  const site_name = (raw?.site_name ?? '').trim()
  const site_english_name = (raw?.site_english_name ?? '').trim()
  return {
    site_name: site_name || (!site_english_name ? DEFAULT_BRANDING.site_name : ''),
    site_english_name: site_english_name || (!site_name ? DEFAULT_BRANDING.site_english_name : ''),
    mail_from_name: (raw?.mail_from_name ?? '').trim(),
    preset,
    logo_style,
    login_title: (raw?.login_title ?? '').trim(),
    login_subtitle: (raw?.login_subtitle ?? '').trim(),
    login_slogan: (raw?.login_slogan ?? '').trim(),
    account_label: (raw?.account_label ?? '').trim(),
    account_placeholder: (raw?.account_placeholder ?? '').trim(),
    login_footer: (raw?.login_footer ?? '').trim(),
  }
}

export function hasInjectedBranding(): boolean {
  return typeof document !== 'undefined' && !!document.getElementById('lingshu-site-config')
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

export function brandTitle(b: SiteBranding): string {
  if (b.site_name && b.site_english_name && b.site_name.toLowerCase() !== b.site_english_name.toLowerCase()) {
    return `${b.site_name} ${b.site_english_name}`
  }
  return b.site_name || b.site_english_name || '灵枢 Lingshu'
}
