import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { Avatar, Button, Drawer, Grid, Layout, Menu, Typography, theme } from 'antd'
import {
  ApiOutlined,
  ApartmentOutlined,
  AppstoreOutlined,
  BarChartOutlined,
  DashboardOutlined,
  ExperimentOutlined,
  KeyOutlined,
  MenuOutlined,
  ProfileOutlined,
  SettingOutlined,
  TagsOutlined,
  TeamOutlined,
  ToolOutlined,
  WalletOutlined,
} from '@ant-design/icons'
import { Outlet, useLocation, useNavigate } from 'react-router-dom'
import { useApp } from '../app'
import { get, isAdmin, type MyProjects } from '../api'
import Logo from './Logo'
import { DUR, EASE_OUT, prefersReducedMotion } from '../motion'

// 换页：新页面从顶部开始，轻轻浮上来，告诉用户"内容换了"；首次进入不动
function PageView() {
  const { pathname } = useLocation()
  const ref = useRef<HTMLDivElement>(null)
  const shown = useRef(pathname)
  // 布局阶段就起动画：新页面的第一帧已经是起点，不会先实后虚闪一下
  useLayoutEffect(() => {
    if (shown.current === pathname) return
    shown.current = pathname
    window.scrollTo(0, 0)
    if (prefersReducedMotion()) return
    const a = ref.current?.animate(
      [{ opacity: 0, transform: 'translateY(6px)' }, { opacity: 1, transform: 'none' }],
      { duration: DUR.base, easing: EASE_OUT },
    )
    return () => a?.cancel()
  }, [pathname])
  return (
    <div ref={ref}>
      <Outlet />
    </div>
  )
}

export default function AppLayout() {
  const { user, t, branding } = useApp()
  const nav = useNavigate()
  const { pathname } = useLocation()
  const { token } = theme.useToken()
  const mobile = !Grid.useBreakpoint().md // 窄屏（手机）把侧边菜单收进抽屉
  const [menuOpen, setMenuOpen] = useState(false)
  // 项目额度组件开着才显示「我的项目」
  const [projectsOn, setProjectsOn] = useState(false)
  useEffect(() => {
    get<MyProjects>('/api/me/projects').then((r) => setProjectsOn(r.enabled)).catch(() => {})
  }, [])
  const go = (path: string) => {
    setMenuOpen(false)
    nav(path)
  }

  const items = [
    { key: '/console', icon: <DashboardOutlined />, label: t('概览', 'Overview') },
    { key: '/console/keys', icon: <KeyOutlined />, label: 'API keys' },
    { key: '/console/models', icon: <TagsOutlined />, label: t('模型与价格', 'Models & pricing') },
    { key: '/console/logs', icon: <BarChartOutlined />, label: t('账户日志', 'Account logs') },
    { key: '/console/wallet', icon: <WalletOutlined />, label: t('钱包充值', 'Wallet & top-up') },
    ...(projectsOn ? [{ key: '/console/projects', icon: <ApartmentOutlined />, label: t('我的项目', 'My projects') }] : []),
    ...(isAdmin(user?.role)
      ? [
          {
            type: 'group' as const,
            label: t('管理', 'Admin'),
            children: [
              { key: '/console/admin/users', icon: <TeamOutlined />, label: t('用户', 'Users') },
              { key: '/console/admin/pricing', icon: <AppstoreOutlined />, label: t('定价', 'Pricing') },
              { key: '/console/admin/channels', icon: <ApiOutlined />, label: t('渠道', 'Channels') },
              { key: '/console/admin/probes', icon: <ExperimentOutlined />, label: t('模型检测', 'Model check') },
              { key: '/console/admin/logs', icon: <ProfileOutlined />, label: t('全站日志', 'All logs') },
              { key: '/console/admin/system', icon: <ToolOutlined />, label: t('系统设置', 'System') },
            ],
          },
        ]
      : []),
  ]

  const sidebar = (
    <div style={{ display: 'flex', flexDirection: 'column', height: '100%' }}>
      <div style={{ padding: '20px 22px 16px', cursor: 'pointer', display: 'flex', alignItems: 'center', gap: 10 }} onClick={() => go('/console')}>
        <Logo size={28} />
        <Typography.Title level={4} style={{ margin: 0 }}>
          {branding.site_name}{' '}
          {branding.site_english_name && <span style={{ fontWeight: 400, fontSize: 15, opacity: 0.6 }}>{branding.site_english_name}</span>}
        </Typography.Title>
      </div>
      <Menu
        mode="inline"
        selectedKeys={[pathname]}
        items={items}
        onClick={(e) => go(e.key)}
        style={{ borderInlineEnd: 'none', flex: 1, overflowY: 'auto' }}
      />
      <div
        onClick={() => go('/console/settings')}
        style={{
          margin: 12,
          padding: '10px 12px',
          borderRadius: 10,
          cursor: 'pointer',
          display: 'flex',
          alignItems: 'center',
          gap: 10,
          background: pathname === '/console/settings' ? token.colorPrimaryBg : token.colorFillQuaternary,
        }}
      >
        <Avatar size={28} style={{ background: token.colorPrimary }}>
          {user?.username.slice(0, 1).toUpperCase()}
        </Avatar>
        <span style={{ flex: 1, overflow: 'hidden', textOverflow: 'ellipsis' }}>{user?.username}</span>
        <SettingOutlined style={{ opacity: 0.6 }} />
      </div>
    </div>
  )

  if (mobile) {
    return (
      <Layout style={{ minHeight: '100%' }}>
        <div
          style={{
            position: 'sticky',
            top: 0,
            zIndex: 10,
            display: 'flex',
            alignItems: 'center',
            gap: 4,
            height: 52,
            padding: '0 8px',
            background: token.colorBgContainer,
            borderBottom: `1px solid ${token.colorBorderSecondary}`,
          }}
        >
          <Button type="text" icon={<MenuOutlined />} aria-label={t('菜单', 'Menu')} onClick={() => setMenuOpen(true)} />
          <span style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer' }} onClick={() => go('/console')}>
            <Logo size={22} />
          <Typography.Text strong style={{ fontSize: 16 }}>
            {branding.site_name}{' '}
            {branding.site_english_name && <span style={{ fontWeight: 400, fontSize: 14, opacity: 0.6 }}>{branding.site_english_name}</span>}
          </Typography.Text>
          </span>
        </div>
        <Drawer
          open={menuOpen}
          onClose={() => setMenuOpen(false)}
          placement="left"
          size={260}
          closable={false}
          styles={{ body: { padding: 0 } }}
        >
          {sidebar}
        </Drawer>
        <Layout.Content>
          <PageView />
        </Layout.Content>
      </Layout>
    )
  }

  return (
    <Layout style={{ minHeight: '100%' }}>
      <Layout.Sider
        width={232}
        theme="light"
        style={{
          borderRight: `1px solid ${token.colorBorderSecondary}`,
          position: 'sticky',
          top: 0,
          height: '100vh',
        }}
      >
        {sidebar}
      </Layout.Sider>
      <Layout.Content>
        <PageView />
      </Layout.Content>
    </Layout>
  )
}
