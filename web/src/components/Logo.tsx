// 站点标志：内置“灵枢（玉琮）”和“问渠（清泉放大镜）”两套矢量图形，跟随站点品牌配置切换。
import { useId } from 'react'
import { useApp } from '../app'
import type { LogoStyle } from '../branding'

export default function Logo({ size = 28, styleOverride, lightStroke }: { size?: number; styleOverride?: LogoStyle; lightStroke?: boolean }) {
  const { branding } = useApp()
  const style = styleOverride ?? branding.logo_style
  const id = useId()
  if (style === 'wenqu') {
    const stroke = lightStroke ? '#ffffff' : '#185f63'
    return (
      <svg width={size} height={size} viewBox="0 0 64 64" aria-hidden style={{ display: 'block', flex: 'none' }}>
        <circle cx="29" cy="29" r="20" fill="none" stroke={stroke} strokeWidth="5.5" />
        <path d="M43.5 43.5L55 55" stroke={stroke} strokeWidth="6" strokeLinecap="round" />
        <path d="M16 24.5C20 20.5 24 20.5 28 24.5C32 28.5 36 28.5 40 24.5" fill="none" stroke={stroke} strokeWidth="3.6" strokeLinecap="round" />
        <path d="M17 34.5C21 30.5 25 30.5 29 34.5C33 38.5 37 38.5 41 34.5" fill="none" stroke={stroke} strokeWidth="3.6" strokeLinecap="round" />
      </svg>
    )
  }
  const light = `${id}-l`
  const dark = `${id}-d`
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" aria-hidden style={{ display: 'block', flex: 'none' }}>
      <defs>
        <linearGradient id={light} x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#a8f5df" />
          <stop offset=".55" stopColor="#4fcfac" />
          <stop offset="1" stopColor="#1f8c70" />
        </linearGradient>
        <linearGradient id={dark} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#3fbf9c" />
          <stop offset="1" stopColor="#0f5c49" />
        </linearGradient>
      </defs>
      <rect width="64" height="64" rx="14" fill="#0b0d12" />
      <path d="M14 10H50L54 14V50L50 54H14L10 50V14Z" fill={`url(#${dark})`} />
      <path d="M10 24.7H18M46 24.7H54M10 39.3H18M46 39.3H54" stroke="#0b0d12" strokeWidth="2.2" opacity=".35" />
      <circle cx="32" cy="32" r="15" fill={`url(#${light})`} />
      <circle cx="32" cy="32" r="15" stroke="#0b0d12" strokeWidth="1.6" fill="none" opacity=".4" />
      <circle cx="32" cy="32" r="8.5" fill="#0b0d12" />
    </svg>
  )
}
