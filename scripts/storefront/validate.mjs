#!/usr/bin/env node
// 可信门面静态包验证：检查目录隔离、清单哈希、资源引用、外链脚本与 Service Worker 限制。
// 既可命令行运行，也可导入 validateStorefront 复用。

import crypto from 'node:crypto'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

export const DEFAULT_REQUIRED_PAGES = ['index.html', 'login.html', 'register.html', 'terms.html', 'privacy.html']
export const DEFAULT_REQUIRED_ICONS = [
  'favicon.ico',
  'favicon.svg',
  'apple-touch-icon.png',
  'favicon-16x16.png',
  'favicon-32x32.png',
  'favicon-48x48.png',
  'favicon-96x96.png',
  'favicon-192x192.png',
  'favicon-512x512.png',
]

const HASHED_NAME = /\.([0-9a-fA-F]{8,})\./
const SHA256_PATTERN = /^[0-9a-f]{64}$/
const COLOR_PATTERN = /^#[0-9a-fA-F]{6}$/
const SERVICE_WORKER_FILE = /^(sw|service-worker|serviceworker)\.js$/i
const WORKBOX_FILE = /^workbox-/i
const MAX_FILES = 5000

function validateRelPath(rel) {
  if (typeof rel !== 'string' || !rel) return '路径为空'
  if (rel.startsWith('/') || rel.includes('\\')) return '路径必须是相对路径且不能含反斜杠'
  for (const ch of rel) {
    const code = ch.codePointAt(0)
    if (code < 0x20 || code === 0x7f) return '路径不能含控制字符'
  }
  const lower = rel.toLowerCase()
  if (
    lower.includes('%2e') ||
    lower.includes('%2f') ||
    lower.includes('%5c') ||
    lower.includes('%00')
  ) {
    return '路径不能含编码分隔符'
  }
  for (const segment of rel.split('/')) {
    if (!segment || segment === '.' || segment === '..') return '路径不能含空段、. 或 ..'
  }
  return ''
}

function walkFiles(root) {
  const files = new Map()
  const errors = []
  let stat
  try {
    stat = fs.statSync(root)
  } catch (error) {
    return { files, errors: [`目录不存在: ${root}`] }
  }
  if (!stat.isDirectory()) return { files, errors: [`不是目录: ${root}`] }

  const pending = ['']
  while (pending.length > 0) {
    const relDir = pending.pop()
    const absDir = relDir ? path.join(root, relDir) : root
    let entries
    try {
      entries = fs.readdirSync(absDir, { withFileTypes: true })
    } catch (error) {
      errors.push(`无法读取目录 ${relDir || '.'}: ${error.message}`)
      continue
    }
    for (const entry of entries) {
      const rel = relDir ? `${relDir}/${entry.name}` : entry.name
      const abs = path.join(root, rel)
      const problem = validateRelPath(rel)
      if (problem) {
        errors.push(`${rel}: ${problem}`)
        continue
      }
      let entryStat
      try {
        entryStat = fs.lstatSync(abs)
      } catch (error) {
        errors.push(`${rel}: 无法读取 (${error.message})`)
        continue
      }
      if (entryStat.isSymbolicLink()) {
        errors.push(`${rel}: 不允许符号链接`)
        continue
      }
      if (entryStat.isDirectory()) {
        pending.push(rel)
        continue
      }
      if (!entryStat.isFile()) {
        errors.push(`${rel}: 只允许普通文件`)
        continue
      }
      if (files.size >= MAX_FILES) {
        errors.push(`文件数量超过 ${MAX_FILES} 上限`)
        return { files, errors }
      }
      files.set(rel, { abs, size: entryStat.size })
    }
  }
  return { files, errors }
}

function fileHash(abs) {
  return crypto.createHash('sha256').update(fs.readFileSync(abs)).digest('hex')
}

function parseAttributes(tag) {
  const attrs = {}
  const body = tag
    .replace(/^<\s*[a-zA-Z][a-zA-Z0-9:-]*/, '')
    .replace(/\/?\s*>$/, '')
  const pattern = /([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*(?:=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>`]+)))?/g
  let match
  while ((match = pattern.exec(body))) {
    const name = match[1].toLowerCase()
    attrs[name] = match[2] ?? match[3] ?? match[4] ?? ''
  }
  return attrs
}

function classifyUrl(raw) {
  const value = raw.trim()
  if (!value) return 'empty'
  if (value.startsWith('#')) return 'fragment'
  if (/^(mailto:|tel:)/i.test(value)) return 'contact'
  if (/^(javascript:|vbscript:)/i.test(value)) return 'script'
  if (/^data:/i.test(value)) return 'data'
  if (value.startsWith('//') || value.startsWith('/\\') || value.startsWith('\\')) return 'protocol-relative'
  if (/^[a-zA-Z][a-zA-Z0-9+.-]*:/.test(value)) return 'external'
  if (value.startsWith('/')) return 'root'
  return 'relative'
}

function stripQuery(value) {
  return value.trim().split(/[?#]/, 1)[0]
}

function checkStorefrontAsset(value, where, files, errors) {
  const clean = stripQuery(value)
  if (!clean.startsWith('/storefront/')) {
    errors.push(`${where}: 资源必须位于 /storefront/ 下: ${value}`)
    return
  }
  const rel = clean.slice('/storefront/'.length)
  const problem = validateRelPath(rel)
  if (problem) {
    errors.push(`${where}: 资源路径非法 ${value} (${problem})`)
    return
  }
  if (!files.has(`storefront/${rel}`)) {
    errors.push(`${where}: 引用的资源不存在 ${value}`)
    return
  }
  const base = path.posix.basename(rel)
  const ext = path.posix.extname(base).toLowerCase()
  if ((ext === '.js' || ext === '.mjs' || ext === '.css') && !HASHED_NAME.test(base)) {
    errors.push(`${where}: JS/CSS 引用必须带内容哈希 ${value}`)
  }
}

function checkIconReference(value, where, files, errors) {
  const clean = stripQuery(value)
  const rel = clean.slice(1)
  if (!files.has(rel)) errors.push(`${where}: 引用的站点图标不存在 ${value}`)
}

function checkSrcset(value, where, files, errors) {
  for (const candidate of value.split(',')) {
    const url = candidate.trim().split(/\s+/, 1)[0]
    if (!url) continue
    checkResourceUrl(url, 'img', where, files, errors)
  }
}

function checkResourceUrl(value, tagName, where, files, errors) {
  const kind = classifyUrl(value)
  if (kind === 'empty' || kind === 'fragment' || kind === 'contact') return
  if (kind === 'script') {
    errors.push(`${where}: 不允许 javascript: 或 vbscript: 地址 ${value}`)
    return
  }
  if (kind === 'data') {
    if ((tagName === 'img' || tagName === 'source') && /^data:image\//i.test(value.trim())) return
    errors.push(`${where}: 只允许图片使用 data: 地址 ${value}`)
    return
  }
  if (kind === 'protocol-relative' || kind === 'external') {
    errors.push(`${where}: 不允许外链资源 ${value}`)
    return
  }
  if (kind === 'relative') {
    errors.push(`${where}: 资源必须使用同源根路径 ${value}`)
    return
  }
  if (value.trim().startsWith('/storefront/')) {
    checkStorefrontAsset(value, where, files, errors)
  } else if (tagName === 'img' || tagName === 'source') {
    const clean = stripQuery(value)
    if (DEFAULT_REQUIRED_ICONS.includes(clean.slice(1))) {
      checkIconReference(value, where, files, errors)
    } else {
      errors.push(`${where}: 图片必须位于 /storefront/ 下 ${value}`)
    }
  }
}

function checkHTML(rel, abs, files, errors, warnings) {
  const raw = fs.readFileSync(abs, 'utf8')
  const html = raw.replace(/<!--[\s\S]*?-->/g, '')
  if (/navigator\.serviceWorker|serviceWorker\.register|serviceWorker\.ready|importScripts\s*\(/i.test(html)) {
    errors.push(`${rel}: 不允许注册 Service Worker`)
  }
  for (const styleBlock of html.matchAll(/<style\b[^>]*>([\s\S]*?)<\/style\s*>/gi)) {
    checkCSSSource(`${rel} <style>`, styleBlock[1], errors)
  }
  const tagPattern = /<\s*([a-zA-Z][a-zA-Z0-9:-]*)(\s[^<>]*?)?\/?>/g
  let match
  while ((match = tagPattern.exec(html))) {
    const tagName = match[1].toLowerCase()
    const tag = match[0]
    const attrs = parseAttributes(tag)
    if (tagName === 'script') {
      if (!attrs.src) errors.push(`${rel}: 不允许内联脚本`)
    }
    if (tagName === 'base') errors.push(`${rel}: 不允许 <base> 标签`)
    if (tagName === 'object' || tagName === 'embed') {
      errors.push(`${rel}: 不允许 <${tagName}> 标签`)
    }
    if (tagName === 'meta' && (attrs['http-equiv'] || '').toLowerCase() === 'refresh') {
      if (/(?:url\s*=\s*)?(?:https?:)?\/\//i.test(attrs.content || '')) {
        errors.push(`${rel}: 不允许跳转到外站的 meta refresh`)
      }
    }
    for (const [name, value] of Object.entries(attrs)) {
      if (/^on[a-z]+$/i.test(name)) {
        errors.push(`${rel}: 不允许内联事件处理器 ${name}`)
      }
    }
    if (attrs.style && /expression\s*\(|javascript:/i.test(attrs.style)) {
      errors.push(`${rel}: 不允许在 style 属性里使用脚本`)
    }
    if (attrs.style && /url\(\s*['"]?(?:https?:)?\/\//i.test(attrs.style)) {
      errors.push(`${rel}: 不允许在 style 属性里引用外链资源`)
    }

    if (tagName === 'script' && attrs.src) {
      if (!attrs.src.trim().startsWith('/storefront/')) {
        errors.push(`${rel}: 脚本必须来自 /storefront/ ${attrs.src}`)
      } else {
        checkStorefrontAsset(attrs.src, `${rel} <script>`, files, errors)
      }
      continue
    }

    if (tagName === 'link' && attrs.href) {
      const relTokens = (attrs.rel || '').toLowerCase().split(/\s+/)
      const isIcon = relTokens.some((token) => token === 'icon' || token === 'shortcut' || token === 'apple-touch-icon')
      if (isIcon) {
        const kind = classifyUrl(attrs.href)
        if (kind === 'root') {
          if (attrs.href.trim().startsWith('/storefront/')) {
            checkStorefrontAsset(attrs.href, `${rel} <link rel="icon">`, files, errors)
          } else {
            checkIconReference(attrs.href, `${rel} <link rel="icon">`, files, errors)
          }
        } else {
          errors.push(`${rel}: 站点图标必须使用同源根路径 ${attrs.href}`)
        }
      } else if (relTokens.some((token) => token === 'stylesheet' || token === 'preload' || token === 'modulepreload' || token === 'manifest')) {
        if (!attrs.href.trim().startsWith('/storefront/')) {
          errors.push(`${rel}: 样式与预加载资源必须位于 /storefront/ 下 ${attrs.href}`)
        } else {
          checkStorefrontAsset(attrs.href, `${rel} <link>`, files, errors)
        }
      } else if (classifyUrl(attrs.href) === 'script') {
        errors.push(`${rel}: 不允许 javascript: 地址 ${attrs.href}`)
      }
      continue
    }

    if (tagName === 'a' && attrs.href !== undefined) {
      const kind = classifyUrl(attrs.href)
      if (kind === 'script') errors.push(`${rel}: 不允许 javascript: 链接 ${attrs.href}`)
      if (kind === 'protocol-relative' || kind === 'external') {
        warnings.push(`${rel}: 外站链接 ${attrs.href}`)
        if ((attrs.target || '').toLowerCase() === '_blank' && !/noopener/i.test(attrs.rel || '')) {
          warnings.push(`${rel}: target="_blank" 缺少 rel="noopener" ${attrs.href}`)
        }
      }
      continue
    }

    if (tagName === 'form') {
      if (attrs.action) {
        const kind = classifyUrl(attrs.action)
        if (kind !== 'empty' && kind !== 'root') {
          errors.push(`${rel}: 表单只能提交到同源地址 ${attrs.action}`)
        }
      }
      continue
    }

    if (attrs.srcset !== undefined) {
      checkSrcset(attrs.srcset, `${rel} <${tagName} srcset>`, files, errors)
    }
    for (const attrName of ['src', 'poster', 'data']) {
      if (attrs[attrName] === undefined) continue
      if (tagName === 'script' && attrName === 'src') continue
      checkResourceUrl(attrs[attrName], tagName, `${rel} <${tagName} ${attrName}>`, files, errors)
    }
  }
}

function checkScript(rel, abs, errors) {
  const source = fs.readFileSync(abs, 'utf8')
  if (/serviceWorker/i.test(source)) {
    errors.push(`${rel}: 不允许使用 Service Worker`)
  }
  if (/\bimportScripts\s*\(/i.test(source)) {
    errors.push(`${rel}: 不允许使用 importScripts`)
  }
  if (/\bnew\s+(?:Shared)?Worker\s*\(/i.test(source)) {
    errors.push(`${rel}: 不允许创建 Worker（CSP worker-src none）`)
  }
  if (/\beval\s*\(|\bnew\s+Function\s*\(/i.test(source)) {
    errors.push(`${rel}: 不允许动态执行代码（eval / new Function）`)
  }
  if (/['"`]javascript:/i.test(source)) {
    errors.push(`${rel}: 不允许 javascript: 地址`)
  }
  const externalPatterns = [
    [/\b(?:fetch|import)\s*\(\s*['"`](?:https?:)?\/\//i, '禁止访问外链资源'],
    [/\bimport\s+(?:[^'"]*?\s+from\s+)?['"](?:https?:)?\/\//i, '禁止导入外链脚本'],
    [/\bnew\s+(?:WebSocket|EventSource)\s*\(\s*['"`](?:wss?|https?):\/\//i, '禁止连接外部实时接口'],
    [/\.open\s*\(\s*['"`][A-Z]+['"`]\s*,\s*['"`](?:https?:)?\/\//i, '禁止访问外链接口'],
  ]
  for (const [pattern, message] of externalPatterns) {
    if (pattern.test(source)) errors.push(`${rel}: ${message}`)
  }
}

function checkCSSSource(where, source, errors) {
  if (/@import\b/i.test(source)) errors.push(`${where}: 不允许 @import`)
  if (/url\(\s*['"]?(?:https?:)?\/\//i.test(source)) errors.push(`${where}: 不允许引用外链资源`)
  if (/\bexpression\s*\(/i.test(source)) errors.push(`${where}: 不允许 CSS expression()`)
  if (/javascript:/i.test(source)) errors.push(`${where}: 不允许 javascript: 地址`)
}

function checkCSS(rel, abs, errors) {
  checkCSSSource(rel, fs.readFileSync(abs, 'utf8'), errors)
}

export function validateStorefront(rootDir, options = {}) {
  const root = path.resolve(rootDir)
  const errors = []
  const warnings = []
  const requiredPages = options.requiredPages ?? DEFAULT_REQUIRED_PAGES
  const requiredIcons = options.requiredIcons ?? DEFAULT_REQUIRED_ICONS
  const requireManifest = options.requireManifest !== false

  const { files, errors: walkErrors } = walkFiles(root)
  errors.push(...walkErrors)

  let manifest = null
  if (!files.has('manifest.json')) {
    if (requireManifest) errors.push('缺少 manifest.json')
  } else {
    try {
      manifest = JSON.parse(fs.readFileSync(files.get('manifest.json').abs, 'utf8'))
    } catch (error) {
      errors.push(`manifest.json 解析失败: ${error.message}`)
    }
  }

  const manifestFiles = new Map()
  if (manifest) {
    if (manifest.schema !== 1) errors.push('manifest.json 的 schema 必须为 1')
    if (!manifest.files || typeof manifest.files !== 'object' || Array.isArray(manifest.files)) {
      errors.push('manifest.json 缺少 files 对象')
    } else {
      for (const [rel, meta] of Object.entries(manifest.files)) {
        const problem = validateRelPath(rel)
        if (problem) {
          errors.push(`manifest 路径 ${rel}: ${problem}`)
          continue
        }
        if (rel === 'manifest.json') {
          errors.push('manifest.json 不能列出自身')
          continue
        }
        const file = files.get(rel)
        if (!file) {
          errors.push(`manifest 列出的文件不存在: ${rel}`)
          continue
        }
        if (!meta || typeof meta !== 'object' || Array.isArray(meta)) {
          errors.push(`manifest 条目格式不对: ${rel}`)
          continue
        }
        if (typeof meta.sha256 !== 'string' || !SHA256_PATTERN.test(meta.sha256)) {
          errors.push(`manifest ${rel} 的 sha256 格式不对`)
          continue
        }
        if (!Number.isInteger(meta.size) || meta.size < 0) {
          errors.push(`manifest ${rel} 的 size 格式不对`)
          continue
        }
        const actualHash = fileHash(file.abs)
        const actualSize = fs.statSync(file.abs).size
        if (actualHash !== meta.sha256) errors.push(`manifest ${rel} 的 sha256 不匹配`)
        if (actualSize !== meta.size) errors.push(`manifest ${rel} 的 size 不匹配`)
        manifestFiles.set(rel, meta)
      }
      for (const rel of files.keys()) {
        if (rel === 'manifest.json') continue
        if (!manifestFiles.has(rel)) errors.push(`文件未列入 manifest: ${rel}`)
      }
    }
    if (!manifest.site) {
      errors.push('manifest.site 缺失')
    } else if (typeof manifest.site !== 'object' || Array.isArray(manifest.site)) {
      errors.push('manifest.site 格式不对')
    } else {
      if (typeof manifest.site.name !== 'string' || !manifest.site.name.trim()) {
        errors.push('manifest.site.name 不能为空')
      }
      if (typeof manifest.site.english_name !== 'string' || !manifest.site.english_name.trim()) {
        errors.push('manifest.site.english_name 不能为空')
      }
      if (typeof manifest.site.primary_color !== 'string' || !COLOR_PATTERN.test(manifest.site.primary_color)) {
        errors.push('manifest.site.primary_color 必须是 #rrggbb')
      }
    }
  }

  for (const rel of requiredPages) {
    if (!files.has(rel)) errors.push(`缺少必需页面: ${rel}`)
    else if (manifest && !manifestFiles.has(rel)) errors.push(`必需页面未列入 manifest: ${rel}`)
  }
  for (const rel of requiredIcons) {
    if (!files.has(rel)) errors.push(`缺少必需站点图标: ${rel}`)
    else if (manifest && !manifestFiles.has(rel)) errors.push(`必需站点图标未列入 manifest: ${rel}`)
  }

  for (const [rel, file] of files) {
    const base = path.posix.basename(rel)
    if (SERVICE_WORKER_FILE.test(base) || WORKBOX_FILE.test(base)) {
      errors.push(`不允许 Service Worker 文件: ${rel}`)
    }
    const ext = path.posix.extname(base).toLowerCase()
    if (!rel.startsWith('storefront/')) {
      if (ext === '.js' || ext === '.mjs' || ext === '.css') {
        errors.push(`脚本和样式必须放在 storefront/ 下: ${rel}`)
      } else if (
        ext !== '.html' &&
        ext !== '.png' &&
        ext !== '.ico' &&
        ext !== '.svg' &&
        rel !== 'manifest.json' &&
        !requiredIcons.includes(rel)
      ) {
        warnings.push(`根目录文件不会被门面路由提供: ${rel}`)
      }
      if (ext === '.html') checkHTML(rel, file.abs, files, errors, warnings)
      continue
    }
    if (ext === '.html') {
      checkHTML(rel, file.abs, files, errors, warnings)
    } else if (ext === '.js' || ext === '.mjs') {
      checkScript(rel, file.abs, errors)
    } else if (ext === '.css') {
      checkCSS(rel, file.abs, errors)
    }
    const hashMatch = base.match(HASHED_NAME)
    if (ext === '.js' || ext === '.mjs' || ext === '.css') {
      if (!hashMatch) {
        errors.push(`CSS/JS 资源文件名必须含 8 位以上内容哈希: ${rel}`)
      } else if (!fileHash(file.abs).startsWith(hashMatch[1].toLowerCase())) {
        errors.push(`文件名哈希与内容不一致: ${rel}`)
      }
    } else if (hashMatch && !fileHash(file.abs).startsWith(hashMatch[1].toLowerCase())) {
      errors.push(`文件名哈希与内容不一致: ${rel}`)
    }
  }

  const fileList = [...files.entries()]
    .map(([rel, file]) => {
      const buffer = fs.readFileSync(file.abs)
      return {
        path: rel,
        size: buffer.length,
        sha256: crypto.createHash('sha256').update(buffer).digest('hex'),
      }
    })
    .sort((a, b) => a.path.localeCompare(b.path))

  return {
    ok: errors.length === 0,
    root,
    manifest,
    files: fileList,
    totalBytes: fileList.reduce((sum, file) => sum + file.size, 0),
    errors,
    warnings,
  }
}

function main() {
  const args = process.argv.slice(2)
  const json = args.includes('--json')
  const dir = args.find((arg) => !arg.startsWith('--'))
  if (!dir) {
    console.error('用法: node scripts/storefront/validate.mjs <门面产物目录> [--json]')
    process.exit(2)
  }
  const result = validateStorefront(dir)
  if (json) {
    console.log(JSON.stringify(result, null, 2))
  } else {
    for (const warning of result.warnings) console.warn(`警告: ${warning}`)
    for (const error of result.errors) console.error(`错误: ${error}`)
    if (result.ok) {
      console.log(`通过: ${result.files.length} 个文件，${result.totalBytes} 字节，manifest 与资源引用一致`)
    } else {
      console.error(`失败: ${result.errors.length} 个错误`)
    }
  }
  process.exit(result.ok ? 0 : 1)
}

const isMain = process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)
if (isMain) main()
