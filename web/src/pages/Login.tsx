import { useEffect, useState } from 'react'
import { Alert, Button, Form, Input } from 'antd'
import { LockOutlined, UserOutlined } from '@ant-design/icons'
import { Link } from 'react-router-dom'
import { ApiError, get, post } from '../api'
import { solveCaptcha } from '../captcha'
import { useApp } from '../app'
import AuthShell from '../components/AuthShell'
import { normalizeRegistration } from '../registration'

export default function Login() {
  const { reload, t, branding } = useApp()
  const [error, setError] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [verifying, setVerifying] = useState(false)
  const [needCaptcha, setNeedCaptcha] = useState(false) // 失败几次后服务端会要求人机验证
  const [registrationEnabled, setRegistrationEnabled] = useState(false)
  const isAcademic = branding.preset === 'academic-split'
  const siteLabel = branding.site_name || branding.site_english_name || '灵枢'
  const subtitle =
    branding.login_subtitle ||
    (isAcademic
      ? t('课题组及校内教师的科研智能支撑平台', 'Research AI platform for faculty and lab members.')
      : t(`登录${siteLabel}控制台，管理 key、用量和余额。`, 'Sign in to manage your keys, usage and balance.'))
  const accountLabel = branding.account_label || (isAcademic ? t('工号 / 邮箱', 'ID / Email') : '')
  const accountPlaceholder = branding.account_placeholder || (isAcademic ? 'name@university.edu.cn' : t('用户名', 'Username'))
  const closedFooter =
    branding.login_footer ||
    (isAcademic
      ? t('首次使用，请联系课题组管理员开通账号', 'First time here? Contact your lab admin for an account.')
      : t('账号由管理员创建，需要请联系管理员。', 'Accounts are created by admins. Ask yours for one.'))

  useEffect(() => {
    get<{ enabled?: boolean; code_required?: boolean; email_required?: boolean; mode?: string }>('/api/auth/registration')
      .then((status) => setRegistrationEnabled(normalizeRegistration(status).enabled))
      .catch(() => {})
  }, [])

  const withCaptcha = async (v: { username: string; password: string }) => {
    setVerifying(true)
    try {
      return { ...v, ...(await solveCaptcha()) }
    } finally {
      setVerifying(false)
    }
  }

  const onFinish = async (v: { username: string; password: string }) => {
    setSubmitting(true)
    setError('')
    try {
      try {
        await post('/api/auth/login', needCaptcha ? await withCaptcha(v) : v)
      } catch (e) {
        if (!(e instanceof ApiError && e.status === 428)) throw e
        setNeedCaptcha(true)
        await post('/api/auth/login', await withCaptcha(v)) // 服务端要求验证时自动算一次再提交
      }
      await reload() // 登录状态更新后，/login 路由会跳回原来要去的页面
    } catch (e) {
      if (e instanceof ApiError && e.data?.captcha) setNeedCaptcha(true)
      setError((e as Error).message)
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <AuthShell
      variant="login"
      subtitle={subtitle}
      footer={
        registrationEnabled ? (
          <>
            {t('还没有账号？', 'No account yet?')}
            <Link to="/register">{t('创建账号', 'Create an account')}</Link>
          </>
        ) : (
          closedFooter
        )
      }
    >
      {error && <Alert type="error" title={error} showIcon style={{ marginBottom: 16 }} />}
      <Form layout="vertical" onFinish={onFinish} requiredMark={false}>
        <Form.Item
          name="username"
          label={isAcademic ? accountLabel : undefined}
          rules={[{ required: true, message: t('请输入用户名', 'Enter your username') }]}
        >
          <Input
            size="large"
            prefix={isAcademic ? undefined : <UserOutlined />}
            placeholder={accountPlaceholder}
            autoFocus
            autoComplete="username"
          />
        </Form.Item>
        <Form.Item
          name="password"
          label={isAcademic ? t('密码', 'Password') : undefined}
          rules={[{ required: true, message: t('请输入密码', 'Enter your password') }]}
        >
          <Input.Password
            size="large"
            prefix={isAcademic ? undefined : <LockOutlined />}
            placeholder={isAcademic ? '••••••••' : t('密码', 'Password')}
            autoComplete="current-password"
          />
        </Form.Item>
        <Button type="primary" htmlType="submit" size="large" block loading={submitting}>
          {verifying ? t('正在进行人机验证…', 'Verifying you are human…') : t('登录', 'Sign in')}
        </Button>
      </Form>
    </AuthShell>
  )
}
