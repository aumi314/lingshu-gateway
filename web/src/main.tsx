import { StrictMode, useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter, Navigate, Outlet, Route, Routes, useLocation } from 'react-router-dom'
import { Alert, App as AntApp, Button, ConfigProvider, Spin, theme } from 'antd'
import type { MappingAlgorithm } from 'antd'
import zhCN from 'antd/locale/zh_CN'
import enUS from 'antd/locale/en_US'
import dayjs from 'dayjs'
import 'dayjs/locale/zh-cn'
import { AppProvider, useApp } from './app'
import { isAdmin } from './api'
import { loginPath, safeNext } from './redirect'
import AppLayout from './components/AppLayout'
import Login from './pages/Login'
import Register from './pages/Register'
import Legal from './pages/Legal'
import Welcome from './pages/Welcome'
import Overview from './pages/Overview'
import Keys from './pages/Keys'
import Models from './pages/Models'
import Logs from './pages/Logs'
import Wallet from './pages/Wallet'
import Settings from './pages/Settings'
import Projects from './pages/Projects'
import Users from './pages/admin/Users'
import Pricing from './pages/admin/Pricing'
import Channels from './pages/admin/Channels'
import Probes from './pages/admin/Probes'
import System from './pages/admin/System'
import { DUR, EASE_IN_OUT, EASE_OUT, useReducedMotion } from './motion'
import './motion.css'
import './style.css'

const keepPrimary: MappingAlgorithm = (seed, derived) => {
  const base = derived as ReturnType<MappingAlgorithm>
  return { ...base, colorPrimary: seed.colorPrimary }
}

// 页面背景跟随主题（Ant Design 只管组件，不管 body）
function ThemedBody({ dark }: { dark: boolean }) {
  const { token } = theme.useToken()
  useEffect(() => {
    document.body.style.background = token.colorBgLayout
    document.body.style.colorScheme = dark ? 'dark' : 'light'
    document.documentElement.dataset.theme = dark ? 'dark' : 'light' // 给自写 CSS 区分明暗
  }, [token.colorBgLayout, dark])
  return null
}

function AuthError({ message, onRetry }: { message: string; onRetry: () => Promise<void> }) {
  const { t } = useApp()
  const [busy, setBusy] = useState(false)
  return (
    <div className="center-screen" style={{ padding: 24 }}>
      <Alert
        type="error"
        showIcon
        title={t('无法确认登录状态', 'Could not verify your session')}
        description={message}
        action={
          <Button
            loading={busy}
            onClick={async () => {
              setBusy(true)
              try {
                await onRetry()
              } finally {
                setBusy(false)
              }
            }}
          >
            {t('重试', 'Retry')}
          </Button>
        }
      />
    </div>
  )
}

function ExternalRedirect({ to }: { to: string }) {
  useEffect(() => {
    window.location.replace(to)
  }, [to])
  return (
    <div className="center-screen">
      <Spin size="large" />
    </div>
  )
}

function useNextTarget(): string {
  const location = useLocation()
  const stateFrom = (location.state as { from?: unknown } | null)?.from
  const queryNext = new URLSearchParams(location.search).get('next')
  return safeNext(typeof stateFrom === 'string' && stateFrom ? stateFrom : queryNext ?? '/console')
}

// 控制台要求登录；没登录就去登录页，登录后回到原来要去的页面
function RequireUser() {
  const { user, authError, retryAuth, externalStorefront } = useApp()
  const location = useLocation()
  if (authError) return <AuthError message={authError} onRetry={retryAuth} />
  if (!user) {
    const next = safeNext(location.pathname + location.search + location.hash)
    if (externalStorefront) return <ExternalRedirect to={loginPath(next)} />
    return <Navigate to="/login" replace state={{ from: next }} />
  }
  return <Outlet />
}

// 已登录（包括刚登录成功）时，回到原来要去的页面
function LoginRoute() {
  const { user } = useApp()
  const next = useNextTarget()
  return user ? <Navigate to={next} replace /> : <Login />
}

function RegisterRoute() {
  const { user } = useApp()
  const next = useNextTarget()
  return user ? <Navigate to={next} replace /> : <Register next={next} />
}

function Root() {
  const { user, loading, dark, lang, branding } = useApp()
  const reducedMotion = useReducedMotion()
  dayjs.locale(lang === 'zh' ? 'zh-cn' : 'en')
  const primaryColor = branding.primary_color || '#4d6bfe'
  return (
    <ConfigProvider
      locale={lang === 'zh' ? zhCN : enUS}
      theme={{
        algorithm: [dark ? theme.darkAlgorithm : theme.defaultAlgorithm, keepPrimary],
        token: {
          colorPrimary: primaryColor,
          borderRadius: 8,
          // 组件动效和自写的 CSS 同一套曲线与时长（motion.css）；系统要求减少动态效果时整体关掉
          motion: !reducedMotion,
          motionDurationFast: `${DUR.instant / 1000}s`,
          motionDurationMid: `${DUR.fast / 1000}s`,
          motionDurationSlow: `${DUR.base / 1000}s`,
          motionEaseOut: EASE_OUT,
          motionEaseInOut: EASE_IN_OUT,
        },
      }}
      // 点按钮不再扩散水波纹：按下的颜色变化已经是回应，波纹只是装饰
      wave={{ disabled: true }}
    >
      <AntApp style={{ height: '100%' }}>
        <ThemedBody dark={dark} />
        {loading ? (
          <div className="center-screen">
            {/* 会话通常几十毫秒就确认完，短于这个时间不闪一下转圈 */}
            <Spin size="large" delay={DUR.slow} />
          </div>
        ) : (
          <Routes>
            <Route index element={<Welcome />} />
            <Route path="login" element={<LoginRoute />} />
            <Route path="register" element={<RegisterRoute />} />
            <Route path="terms" element={<Legal kind="terms" />} />
            <Route path="privacy" element={<Legal kind="privacy" />} />
            <Route path="console" element={<RequireUser />}>
              <Route element={<AppLayout />}>
                <Route index element={<Overview />} />
                <Route path="keys" element={<Keys />} />
                <Route path="models" element={<Models />} />
                <Route path="logs" element={<Logs />} />
                <Route path="wallet" element={<Wallet />} />
                <Route path="projects" element={<Projects />} />
                <Route path="settings" element={<Settings />} />
                {isAdmin(user?.role) && (
                  <Route path="admin">
                    <Route path="users" element={<Users />} />
                    <Route path="pricing" element={<Pricing />} />
                    <Route path="groups" element={<Navigate to="/console/admin/pricing?tab=groups" replace />} />
                    <Route path="models" element={<Navigate to="/console/admin/pricing" replace />} />
                    <Route path="channels" element={<Channels />} />
                    <Route path="probes" element={<Probes />} />
                    <Route path="logs" element={<Logs admin />} />
                    <Route path="system" element={<System />} />
                  </Route>
                )}
                <Route path="*" element={<Navigate to="/console" replace />} />
              </Route>
            </Route>
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        )}
      </AntApp>
    </ConfigProvider>
  )
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <BrowserRouter>
      <AppProvider>
        <Root />
      </AppProvider>
    </BrowserRouter>
  </StrictMode>,
)
