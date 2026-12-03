import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { Alert, App, Button, Card, Col, Collapse, Empty, Form, Modal, Progress, Row, Select, Space, Statistic, Table, Tag, Tooltip, Typography } from 'antd'
import { CheckCircleFilled, CloseCircleFilled, ExclamationCircleFilled, InfoCircleFilled, LoadingOutlined, MinusCircleOutlined } from '@ant-design/icons'
import dayjs from 'dayjs'
import { get, post, type Channel } from '../../api'
import { tokens, useApp } from '../../app'

// 模型检测（docs/decisions.md「模型检测」）：选渠道和模型发起检测，和官方样本对比，逐项给出结论。
type Status = 'pass' | 'warn' | 'fail' | 'info' | 'unknown' | 'na'
type Item = { key: string; title: string; status: Status; summary: string; details?: Record<string, unknown>; rule_id?: string }
type Rule = {
  id: string
  block: string
  title: string
  applies_to: unknown
  thresholds?: Record<string, unknown>
  evidence: unknown
  source: unknown
  state: string
  version: string
}
type Block = { key: 'capability' | 'billing' | 'experience'; title: string; verdict?: string; items: Item[] }
type QualityCheck = { number: number; status: Status; items: Item[] }
type Availability = {
  sent_questions: number
  first_usable: number
  final_usable: number
  sends: number
  cancelled: number
  unscheduled: number
}
type Metrics = {
  requests?: number
  errors?: number
  input_tokens?: number
  output_tokens?: number
  cached_tokens?: number
  first_token_ms?: number
  tokens_per_sec?: number
  chars_per_sec?: number
  output_cps_samples?: number
  output_cps_missing_reason?: string
  ttft_samples?: number
  output_tps_samples?: number
  ttft_missing_reason?: string
  output_tps_missing_reason?: string
  [key: string]: number | string | undefined
}
type Call = {
  item: string; system?: string; prompt: string; effort?: string; text: string; tool_calls?: { name: string; arguments: string }[]
  error?: string; input_tokens: number; cached_tokens: number; output_tokens: number; reasoning_tokens: number
  id?: string; service_tier?: string; first_token_ms: number; visible_first_ms?: number; total_ms: number
}
type Report = {
  baseline: string
  mode?: 'protocol'
  probe_mode?: 'quality' | 'fingerprint'
  format_version?: number
  rule_version?: string
  baseline_id?: string
  channel_key_id?: number
  protocol?: 'responses' | 'chat' | 'messages'
  disguise?: boolean
  template?: string
  score: number | null
  verdict: string
  stop_reason?: string
  stop_message?: string
  stop_call_index?: number
  counts?: { planned: number; sent: number; completed: number; failed: number; skipped: number }
  availability?: Availability
  items: Item[] | null
  observations: Item[] | null
  quality_checks?: QualityCheck[]
  blocks?: Block[]
  rules?: Rule[]
  metrics: Metrics
  calls: Call[]
}
type Run = {
  id: number; created_at: string; finished_at: string | null; created_by: string; channel_id: number | null; channel_name: string
  model: string; upstream_model: string; baseline: string; preset: 'quality' | 'fingerprint' | 'quick' | 'full'; status: 'running' | 'done' | 'failed'
  score: number | null; verdict: string; cost: string; report?: Report; progress?: [number, number]
}

const statusIcon: Record<Status, ReactNode> = {
  pass: <CheckCircleFilled style={{ color: '#52c41a' }} />,
  warn: <ExclamationCircleFilled style={{ color: '#faad14' }} />,
  fail: <CloseCircleFilled style={{ color: '#ff4d4f' }} />,
  info: <InfoCircleFilled style={{ color: '#1677ff' }} />,
  unknown: <ExclamationCircleFilled style={{ color: '#8c8c8c' }} />,
  na: <MinusCircleOutlined style={{ color: '#bfbfbf' }} />,
}
const statusColor: Record<Status, string> = { pass: 'green', warn: 'orange', fail: 'red', info: 'blue', unknown: 'default', na: 'default' }

export default function Probes() {
  const { t, money } = useApp()
  const { message } = App.useApp()
  const [channels, setChannels] = useState<Channel[]>([])
  const [baselines, setBaselines] = useState<string[]>([])
  const [protocolModels, setProtocolModels] = useState<string[]>([]) // 走 Messages 协议检测的型号（Claude）；没有官方样本时只做协议层检测
  const [runs, setRuns] = useState<Run[]>([])
  const [selected, setSelected] = useState<Run | null>(null)
  const [startingMode, setStartingMode] = useState<'quality' | 'fingerprint' | null>(null)
  const [form] = Form.useForm<{ channel_id?: number; model?: string }>()
  const channelID = Form.useWatch('channel_id', form)

  const statusText: Record<Status, string> = {
    pass: t('通过', 'Pass'), warn: t('需关注', 'Check'), fail: t('不通过', 'Fail'), info: t('参考', 'Info'),
    unknown: t('无法判定', 'Unknown'), na: t('不适用', 'N/A'),
  }

  const loadRuns = useCallback(async () => {
    try { setRuns(await get<Run[]>('/api/admin/probes')) } catch (e) { message.error((e as Error).message) }
  }, [message])
  const open = useCallback(async (id: number) => {
    try { setSelected(await get<Run>(`/api/admin/probes/${id}`)) } catch (e) { message.error((e as Error).message) }
  }, [message])

  useEffect(() => {
    get<Channel[]>('/api/admin/channels').then(setChannels).catch((e) => message.error(e.message))
    get<{ models: string[]; protocol_models?: string[] }>('/api/admin/probe-baselines').then((r) => { setBaselines(r.models); setProtocolModels(r.protocol_models ?? []) }).catch(() => {})
    void loadRuns()
  }, [loadRuns, message])

  // 进行中的检测每 2 秒刷新一次进度
  const running = selected?.status === 'running' || runs.some((r) => r.status === 'running')
  const runningSelectionID = selected?.status === 'running' ? selected.id : undefined
  useEffect(() => {
    if (!running) return
    let cancelled = false
    let refreshing = false
    const timer = setInterval(() => {
      void loadRuns()
      if (runningSelectionID == null || refreshing) return
      refreshing = true
      void get<Run>(`/api/admin/probes/${runningSelectionID}`).then((result) => {
        if (!cancelled) setSelected((current) => current?.id === runningSelectionID && current.status === 'running' ? result : current)
      }).catch((error: Error) => {
        if (!cancelled) message.error(error.message)
      }).finally(() => { refreshing = false })
    }, 2000)
    return () => {
      cancelled = true
      clearInterval(timer)
    }
  }, [running, runningSelectionID, loadRuns, message])

  const probeChannels = channels.filter((c) => (c.base_url_responses || c.base_url_chat || c.base_url_messages || c.base_url_systemone) && c.models.length > 0)
  const channel = probeChannels.find((c) => c.id === channelID)
  const models = channel?.models ?? []
  const modelNote = (name: string) => {
    if (protocolModels.includes(name)) {
      return { ok: true, note: baselines.includes(name) ? '' : t('（协议检测）', ' (protocol check)') }
    }
    if (baselines.includes(name)) return { ok: true, note: '' }
    return { ok: false, note: t('（暂无官方样本）', ' (no baseline)') }
  }

  const start = async (preset: 'quality' | 'fingerprint') => {
    const v = await form.validateFields()
    setStartingMode(preset)
    try {
      // 对照型号就是站内模型名（没有官方样本的模型选不了）
      const r = await post<{ id: number }>('/api/admin/probes', { channel_id: v.channel_id, model: v.model, preset })
      message.success(t('检测已开始，后台运行，关掉页面也会跑完', 'Started; it keeps running in the background'))
      await loadRuns()
      await open(r.id)
    } catch (e) {
      message.error((e as Error).message)
    } finally {
      setStartingMode(null)
    }
  }

  return (
    <div className="page" style={{ maxWidth: 1400 }}>
      <Typography.Title level={3} className="page-title">{t('模型检测', 'Model check')}</Typography.Title>
      <Typography.Paragraph type="secondary">
        {t(
          '选渠道和模型，按真实客户端的请求形态直接发一组检测请求，检查型号、推理强度、工具调用和上下文表现。检测请求不走路由、不进调用日志、不扣用户余额；花费按站内价估算，由渠道承担。',
          'Sends probe requests shaped like real clients straight to the selected channel and checks model identity, reasoning, tool use and context behavior. Probe requests bypass routing, are not logged as calls and are not charged to users.',
        )}
      </Typography.Paragraph>

      <Card style={{ marginBottom: 16 }}>
        <Form form={form} layout="inline" style={{ rowGap: 12 }}>
          <Form.Item name="channel_id" label={t('渠道', 'Channel')} rules={[{ required: true, message: t('选择渠道', 'Pick a channel') }]}>
            <Select style={{ width: 220 }} showSearch optionFilterProp="label" onChange={() => form.setFieldValue('model', undefined)}
              options={probeChannels.map((c) => ({ value: c.id, label: c.name + (c.enabled ? '' : t('（已停用）', ' (disabled)')) }))} />
          </Form.Item>
          <Form.Item name="model" label={t('模型', 'Model')} rules={[{ required: true, message: t('选择模型', 'Pick a model') }]}>
            <Select style={{ width: 280 }} showSearch disabled={!channelID}
              options={models.map((m) => {
                const n = modelNote(m.model_name)
                return {
                  value: m.model_name,
                  disabled: !n.ok, // 只拦没有样本的型号；按钮需要的地址交给后端校验
                  label: (m.upstream_name && m.upstream_name !== m.model_name ? `${m.model_name} ← ${m.upstream_name}` : m.model_name) + n.note,
                }
              })} />
          </Form.Item>
          <Space>
            <Tooltip title={t('约 24–38 个计划请求（触发扩测时最多增加 30 个），覆盖 11 项检测', 'About 24–38 planned requests (up to +30 on expansion), covering 11 checks')}>
              <Button type="primary" loading={startingMode === 'quality'} disabled={!!startingMode} onClick={() => void start('quality')}>{t('渠道质量测试', 'Channel quality')}</Button>
            </Tooltip>
            <Tooltip title={t('约 390–693 个短请求，按答案分布计算型号匹配度', 'About 390–693 short requests to score model similarity from answer distributions')}>
              <Button loading={startingMode === 'fingerprint'} disabled={!!startingMode} onClick={() => void start('fingerprint')}>{t('模型指纹辨别', 'Model fingerprint')}</Button>
            </Tooltip>
          </Space>
        </Form>
        {baselines.length === 0 && <Alert style={{ marginTop: 12 }} type="warning" showIcon title={t('没有官方样本，无法检测', 'No baselines available')} />}
      </Card>

      <Modal
        open={!!selected}
        width={1180}
        title={selected ? t(`检测结果 · ${selected.channel_name} · ${selected.model}`, `Result · ${selected.channel_name} · ${selected.model}`) : ''}
        onCancel={() => setSelected(null)}
        footer={selected?.status !== 'running' && selected?.report && isFlatQuality(selected.report)
          ? null : <Button onClick={() => setSelected(null)}>{t('关闭', 'Close')}</Button>}
        destroyOnHidden
      >
        {selected && <Result run={selected} protocol={protocolModels.includes(selected.baseline) && !baselines.includes(selected.baseline)} statusIcon={statusIcon} statusText={statusText} />}
      </Modal>

      <Card title={t('检测记录', 'History')} size="small">
        <Table<Run>
          rowKey="id"
          size="small"
          dataSource={runs}
          pagination={false}
          scroll={{ x: 'max-content' }}
          onRow={(r) => ({ onClick: () => open(r.id), style: { cursor: 'pointer' } })}
          rowClassName={(r) => (r.id === selected?.id ? 'ant-table-row-selected' : '')}
          locale={{ emptyText: <Empty description={t('还没有检测记录', 'No checks yet')} /> }}
          columns={[
            { title: t('时间', 'Time'), dataIndex: 'created_at', render: (v: string) => <span className="nowrap">{dayjs(v).format('MM-DD HH:mm')}</span> },
            { title: t('渠道', 'Channel'), dataIndex: 'channel_name' },
            { title: t('模型', 'Model'), render: (_, r) => <span className="mono">{r.model}</span> },
            { title: t('检测类型', 'Check type'), dataIndex: 'preset', render: (v: string) => v === 'quality' || v === 'quick' ? (v === 'quick' ? t('快速', 'Quick') : t('渠道质量测试', 'Channel quality')) : v === 'fingerprint' ? t('模型指纹辨别', 'Model fingerprint') : t('完整', 'Full') },
            { title: t('得分', 'Score'), render: (_, r) => r.status === 'running' ? <RunningTag run={r} /> : r.score == null ? <Tag>{t('无评分', 'No score')}</Tag> : <b>{r.score}%</b> },
            { title: t('结论', 'Verdict'), dataIndex: 'verdict', render: (v: string, r) => <span style={{ whiteSpace: 'normal' }}>{v || '—'}{r.status === 'failed' && r.preset === 'quality' && ['通过', '不通过', '无法判定'].includes(v) && <Tag color="orange" style={{ marginInlineStart: 8 }}>{t('已中止', 'Stopped')}</Tag>}</span> },
            { title: t('花费', 'Cost'), dataIndex: 'cost', align: 'right', render: (v: string) => money(v, 4) },
          ]}
        />
      </Card>
    </div>
  )
}

function RunningTag({ run }: { run: Run }) {
  const { t } = useApp()
  const [done, total] = run.progress ?? [0, 0]
  // 显示已完成 / 总数：完整档 500 多个请求，按百分比要 6 个请求才涨 1%，看起来像卡住
  return <Tag icon={<LoadingOutlined />} color="processing">{total ? `${done} / ${total}` : t('检测中', 'Running')}</Tag>
}

function reportMode(run: Run): 'quality' | 'fingerprint' {
  if (run.report?.probe_mode) return run.report.probe_mode
  return run.preset === 'full' ? 'fingerprint' : 'quality'
}

function isV3(report: Report | undefined): boolean {
  return report?.format_version === 3 && report.probe_mode === 'quality'
}

function isFlatQuality(report: Report): boolean {
  return isV3(report) && (report.rule_version === 'quality-v3.3' || report.rule_version === 'quality-v3.4')
}

function isLegacyReport(run: Run): boolean {
  if (run.preset === 'quick' || run.preset === 'full') return true
  return run.preset === 'quality' && !isV3(run.report)
}

// 指标卡片只放短值；测不到时显示“未测到”，原因放进悬停提示，不把长句塞进卡片
type MetricCell = { value: string; hint?: string }
function metricText(value: number | undefined, samples: number | undefined, missingReason: string | undefined, format: (n: number) => string, t: (zh: string, en: string) => string): MetricCell {
  if (value !== undefined) return { value: format(value), hint: `${t('样本', 'Samples')} ${samples ?? '—'}` }
  return { value: t('未测到', 'Not measured'), hint: missingReason || t('无样本', 'No samples') }
}

function usableFraction(usable: number, sent: number, t: (zh: string, en: string) => string): string {
  return sent > 0 ? `${usable}/${sent}（${((usable * 100) / sent).toFixed(1)}%）` : `${usable}/${sent}（${t('无百分比', 'no percentage')}）`
}

function AvailabilityLine({ availability }: { availability: Availability }) {
  const { t } = useApp()
  return <div className="muted" style={{ marginBottom: 12 }}>
    {t('首次可用', 'First attempt usable')} {usableFraction(availability.first_usable, availability.sent_questions, t)} · {t('最终可用', 'Usable after retries')} {usableFraction(availability.final_usable, availability.sent_questions, t)} · {t('发送', 'Sends')} {availability.sends} · {t('取消', 'Cancelled')} {availability.cancelled} · {t('未调度', 'Unscheduled')} {availability.unscheduled}
  </div>
}

function reportNumber(value: unknown): number | undefined {
  return typeof value === 'number' && Number.isFinite(value) ? value : undefined
}

function qualityAnswerResult(items: Item[], t: (zh: string, en: string) => string): { status: Status; fact: string } {
  const answers = items.find((item) => item.key === 'reasoning_answers')
  const details = answers?.details
  const saved = answers?.summary.match(/答对 (\d+)\/(\d+)/)
  const valid = reportNumber(details?.valid) ?? (saved ? Number(saved[2]) : 0)
  const correct = reportNumber(details?.correct) ?? (saved ? Number(saved[1]) : undefined)
  const planned = reportNumber(details?.planned) ?? 5
  if (valid === 0 || correct === undefined) return { status: 'unknown', fact: '' }
  const complete = valid >= planned
  const count = `${correct}/${valid}`
  return {
    status: valid - correct >= 2 ? 'fail' : complete ? 'pass' : 'unknown',
    fact: complete ? count : t(`${count} · 计划 ${planned} 题`, `${count} · ${planned} planned`),
  }
}

function qualityMetric(number: number, items: Item[], metrics: Metrics, t: (zh: string, en: string) => string): { status: Status; fact: string } {
  type Values = { actual?: number; baseline?: number }
  const missing = t('未测到', 'Not measured')
  const paired = ({ actual, baseline }: Values, format: (n: number) => string) =>
    actual === undefined ? missing : baseline === undefined ? format(actual) : `${format(actual)} / ${format(baseline)}`
  if (number === 3) {
    const details = items.find((item) => item.key === 'injection')?.details
    const actual = reportNumber(details?.median_input_tokens)
    const baseline = reportNumber(details?.baseline_tokens)
    const tolerance = reportNumber(details?.alert_extra_tokens) ?? 1000
    const status = actual === undefined || baseline === undefined ? 'unknown' : actual - baseline > tolerance ? 'fail' : 'pass'
    const fact = actual === undefined ? '' : paired({ actual, baseline }, (n) => `${n} token`)
    return { status, fact }
  }
  const comparison = items.find((item) => item.key === (number === 8 ? 'first_token' : 'speed'))?.details?.comparison as
    { actual?: Metrics; baseline?: Metrics } | undefined
  const metric = (key: string): Values => {
    const actual = reportNumber(comparison?.actual?.[key])
    const baseline = reportNumber(comparison?.baseline?.[key])
    return baseline !== undefined && baseline > 0 && actual !== undefined
      ? { actual, baseline }
      : { actual: reportNumber(metrics[key]) ?? actual }
  }
  if (number === 8) {
    const short = metric('first_token_ms')
    const long = metric('long_first_token_ms')
    const slow = [short, long].some(({ actual, baseline }) =>
      actual !== undefined && baseline !== undefined && actual * 10 > baseline * 13)
    const status = slow ? 'fail' : short.baseline !== undefined && long.baseline !== undefined ? 'pass' : 'unknown'
    const seconds = (n: number) => `${(n / 1000).toFixed(1)}s`
    const fact = short.actual === undefined && long.actual === undefined
      ? '' : `${t('短', 'Short')} ${paired(short, seconds)} · ${t('长', 'Long')} ${paired(long, seconds)}`
    return { status, fact }
  }
  const speed = metric('chars_per_sec')
  const tokenSpeed = metric('public_tokens_per_sec')
  const status = speed.actual === undefined || speed.baseline === undefined ? 'unknown'
    : speed.actual * 10 < speed.baseline * 7 ? 'fail' : 'pass'
  const decimal = (n: number) => n.toFixed(1)
  const fact = [
    speed.actual === undefined ? '' : `${paired(speed, decimal)} char/s`,
    tokenSpeed.actual === undefined ? '' : `${paired(tokenSpeed, decimal)} tok/s`,
  ].filter(Boolean).join(' · ')
  return { status, fact }
}

function FlatQualityResult({ run, report }: { run: Run; report: Report }) {
  const { t, money } = useApp()
  const titles = [
    t('可请求性', 'Availability'), t('混池', 'Pool consistency'), t('注入', 'Injection'),
    t('上下文', 'Context'), t('推理模式', 'Reasoning mode'), t('智商', 'Answer accuracy'),
    t('指令遵循', 'Instruction following'), t('首字', 'First token'), t('输出速度', 'Output speed'),
    t('协议规范', 'Protocol'), t('账面', 'Reported usage'),
  ]
  const created = dayjs(run.created_at)
  const elapsed = run.finished_at ? dayjs(run.finished_at).diff(created) : NaN
  const duration = Number.isFinite(elapsed) && elapsed >= 0 ? `${(elapsed / 1000).toFixed(1)}s` : '—'
  const checks = new Map(report.quality_checks?.map((check) => [check.number, check]))
  return (
    <>
      <div className="muted">{created.format('YYYY-MM-DD HH:mm')} · {t('耗时', 'Duration')} {duration} · {t('花费约', 'Estimated cost')} {money(run.cost, 4)}</div>
      <ol aria-label={t('检测项', 'Checks')} style={{ marginBlock: '12px 0', paddingInlineStart: 24 }}>
        {titles.map((title, index) => {
          const number = index + 1
          const check = checks.get(number)
          const items = check?.items ?? []
          const { fact, status } = number === 6 ? qualityAnswerResult(items, t)
            : [3, 8, 9].includes(number) ? qualityMetric(number, items, report.metrics, t)
            : { fact: flatQualityFact(number, items, report, t), status: check?.status }
          const abnormal = status === 'fail' || status === 'warn'
          const label = abnormal ? t('异常', 'Abnormal') : status === 'pass' ? t('正常', 'Normal') : t('没测成', 'Not verified')
          return (
            <li key={number} style={{ paddingBlock: 6 }}>
              <Space size={8} wrap>
                <Typography.Text strong>{title}</Typography.Text>
                <Tag color={abnormal ? 'red' : status === 'pass' ? 'green' : undefined}>{label}</Tag>
                {fact && <Typography.Text type="secondary">{fact}</Typography.Text>}
              </Space>
            </li>
          )
        })}
      </ol>
    </>
  )
}

function flatQualityFact(number: number, items: Item[], report: Report, t: (zh: string, en: string) => string): string {
  const find = (key: string) => items.find((item) => item.key === key)
  if (number === 1) {
    const item = find('availability')
    const stats = report.availability
    const failures = item?.details?.failure_counts as Record<string, number> | undefined
    const labels = {
      quota: t('余额不足', 'Quota exhausted'), rate_limit: t('限流', 'Rate limited'), overloaded: t('过载', 'Overloaded'),
      blocked: t('拦截', 'Blocked'), refused: t('请求被拒', 'Rejected'), missing_content: t('空内容', 'Empty response'),
      timeout: t('超时', 'Timeout'), stream_interrupted: t('流中断', 'Interrupted stream'),
      read_error: t('读取响应失败', 'Response read error'),
      incomplete: t('未正常完成', 'Incomplete'), connection_error: t('连接失败', 'Connection error'),
    }
    const stopReasons: Record<string, string> = {
      low_availability: t('主体可用率低于 80%，已中止', 'Stopped below 80% body availability'),
      preflight_failed: t('核验请求均失败，已中止', 'All preflight requests failed'),
      quota: t('余额不足，已中止', 'Stopped when quota ran out'),
      billing_anomaly: t('上游异常计费，已中止', 'Stopped after a billing anomaly'),
      cancelled: t('检测已取消', 'Check cancelled'), timeout: t('检测超时', 'Check timed out'),
    }
    const rates = stats
      ? `${t('首次可用', 'First attempt usable')} ${usableFraction(stats.first_usable, stats.sent_questions, t)} · ${t('重试后可用', 'Usable after retries')} ${usableFraction(stats.final_usable, stats.sent_questions, t)}`
      : item?.summary
    const failureText = Object.keys(failures ?? {}).sort().map((kind) =>
      `${labels[kind as keyof typeof labels] ?? t('请求错误', 'Request error')} ${failures?.[kind]}`).join('、')
    return [rates, failureText, report.stop_reason && stopReasons[report.stop_reason]].filter(Boolean).join(' · ')
  }
  if (number === 11) {
    const output = find('output_usage')
    const cache = find('cache')
    const cacheDetails = cache?.details
    const hitRate = reportNumber(cacheDetails?.reported_median_input_share_pct ?? cacheDetails?.median_input_share_pct)
    const cacheNote = cacheDetails?.rates_suppressed ? t('（上游自报，报数有疑点）', ' (upstream-reported, questionable)')
      : cache?.status === 'unknown' ? t('（仅已核验轮次）', ' (verified turns only)') : ''
    const cacheFact = hitRate === undefined
      ? cache?.summary ?? t('缓存命中率未核验', 'Cache hit rate unverified')
      : `${t('缓存命中率', 'Cache hit rate')} ${hitRate.toFixed(1)}%${cacheNote}`
    const hits = reportNumber(cacheDetails?.cached_calls)
    const odd = reportNumber(cacheDetails?.odd_block_calls)
    const alignment = report.protocol !== 'messages' && cacheDetails?.is_messages !== true
      ? hits && odd !== undefined ? `${hits - odd}/${hits} ${t('为 128 整数倍', 'are multiples of 128')}` : t('128 整数倍未核验', '128-token alignment unverified')
      : ''
    return [find('input_usage')?.summary ?? t('输入报数未核验', 'Input counts unverified'),
      typeof output?.details?.summary_fact === 'string' ? output.details.summary_fact : output?.summary ?? t('输出报数未核验', 'Output counts unverified'),
      cacheFact, alignment].filter(Boolean).join(' · ')
  }
  const protocolKeys = ['protocol_format', 'tool', 'tokens']
  return items.filter((item) => number !== 10 || protocolKeys.includes(item.key))
    .map((item) => item.status === 'unknown' ? item.summary.split(/[\[{]/, 1)[0].trim() : item.summary).filter(Boolean).join(' · ')
}

function Result({ run, protocol, statusIcon, statusText }: { run: Run; protocol: boolean; statusIcon: Record<Status, ReactNode>; statusText: Record<Status, string> }) {
  const { t, money } = useApp()
  const [item, setItem] = useState<string | undefined>()
  const r = run.report
  const calls = useMemo(() => (r?.calls ?? []).filter((c) => !item || c.item === item), [r, item])
  const stopReasonText = (reason?: string) => {
    switch (reason) {
      case 'billing_anomaly': return t('上游异常计费', 'Billing anomaly')
      case 'quota': return t('渠道余额不足', 'Channel balance exhausted')
      case 'preflight_failed': return t('核验请求失败', 'Preflight requests failed')
      case 'cancelled': return t('检测已取消', 'Check cancelled')
      case 'timeout': return t('检测超时', 'Check timed out')
      default: return reason || t('未知原因', 'Unknown')
    }
  }
  if (run.status === 'running') {
    const [done, total] = run.progress ?? [0, 0]
    return (
      <div>
        <Space direction="vertical" style={{ width: '100%' }}>
          <Typography.Text>{t(`正在检测 ${run.channel_name} 的 ${run.model}（${protocol ? '协议检测' : `对照 ${run.baseline}`}）…`, `Checking ${run.model} on ${run.channel_name}…`)}</Typography.Text>
          <Progress percent={total ? Math.floor((done * 100) / total) : 0} status="active" format={() => `${done} / ${total || '?'}`} />
          <Typography.Text type="secondary">{t('检测在后台运行，关掉这个窗口也会继续，跑完在检测记录里点开查看。', 'Runs in the background; you can close this window.')}</Typography.Text>
        </Space>
      </div>
    )
  }
  if (!r) {
    return <Alert type="error" showIcon title={t('检测失败', 'Check failed')} description={run.verdict} />
  }
  if (isFlatQuality(r)) return <FlatQualityResult run={run} report={r} />
  const v3 = isV3(r)
  if (run.status === 'failed' && !v3) {
    const counts = r.counts
    return (
      <div>
        <Alert type="error" showIcon title={t('检测未完成', 'Check incomplete')} description={<Space direction="vertical" size={4} style={{ width: '100%' }}>
          <span>{run.verdict || r.verdict}</span>
          {r.stop_message && <span>{r.stop_message}</span>}
          <span className="muted">{t(`已发 ${counts?.sent ?? 0} / 计划 ${counts?.planned ?? 0} 个请求`, `Sent ${counts?.sent ?? 0} of ${counts?.planned ?? 0} planned requests`)}</span>
        </Space>} />
        {r.availability && <AvailabilityLine availability={r.availability} />}
        {isLegacyReport(run) && <Tag color="orange" style={{ marginTop: 12 }}>{t('旧规则', 'Legacy rules')}</Tag>}
        <Typography.Text type="secondary">{t('规则版本', 'Rules')}：{r.rule_version || t('未记录', 'Unrecorded')} · {t('基准标识', 'Baseline ID')}：{r.baseline_id || t('未记录', 'Unrecorded')} · {t('所用 key', 'Key')}：{r.channel_key_id || t('未记录', 'Unrecorded')}</Typography.Text>
        <Card size="small" title={t('失败证据', 'Failure evidence')} style={{ marginTop: 12 }}>
          <Space wrap style={{ marginBottom: r.calls.length ? 12 : 0 }}>
            <Tag color="red">{t('触发原因', 'Trigger')}：{stopReasonText(r.stop_reason)}{r.stop_call_index != null && <span>{`（第 ${r.stop_call_index + 1} 个请求）`}</span>}</Tag>
            <Tag>{counts ? <span>{`调用统计：计划 ${counts.planned} · 已发 ${counts.sent} · 完成 ${counts.completed} · 失败 ${counts.failed} · 跳过 ${counts.skipped}`}</span> : '调用统计：—'}</Tag>
          </Space>
          {r.calls.length > 0 && <Table<Call>
            rowKey={(_, i) => String(i)}
            rowClassName={(_, i) => (r.stop_call_index === i ? 'ant-table-row-selected' : '')}
            size="small"
            dataSource={r.calls}
            pagination={{ pageSize: 20 }}
            columns={[
              { title: '#', render: (_, __, i) => i + 1, width: 56 },
              { title: t('检测项', 'Check'), dataIndex: 'item' },
              { title: t('提示词', 'Prompt'), render: (_, c) => <Tooltip title={<pre style={{ whiteSpace: 'pre-wrap', margin: 0 }}>{c.prompt}</pre>}><span>{short(c.prompt, 60)}</span></Tooltip> },
              { title: t('错误', 'Error'), render: (_, c) => c.error ? <Typography.Text type="danger">{short(c.error, 120)}</Typography.Text> : '—' },
              { title: t('输入 tokens', 'Input tokens'), dataIndex: 'input_tokens' },
            ]}
          />}
        </Card>
      </div>
    )
  }
  const isFingerprint = reportMode(run) === 'fingerprint'
  const rulesById = new Map((r.rules ?? []).map((rule) => [rule.id, rule]))
  const list = (items: Item[]) => (
    <div>
      {items.map((it) => {
        const rule = v3 ? rulesById.get(it.rule_id ?? '') : undefined
        const evidence = rule ? (
          <Space direction="vertical" size={4} style={{ width: '100%' }}>
            <div><Typography.Text type="secondary">{t('规则', 'Rule')}：</Typography.Text><span className="mono">{rule.id}</span> · {rule.title} · {rule.state === 'decidable' ? t('可判定', 'Decidable') : t('观察', 'Observation')} · {rule.version}</div>
            <div><Typography.Text type="secondary">{t('阈值', 'Thresholds')}：</Typography.Text><span className="mono">{JSON.stringify(rule.thresholds ?? {})}</span></div>
            <div><Typography.Text type="secondary">{t('依据', 'Evidence')}：</Typography.Text><span className="mono">{JSON.stringify(rule.evidence)}</span></div>
            <div><Typography.Text type="secondary">{t('来源', 'Source')}：</Typography.Text><span className="mono">{JSON.stringify(rule.source)}</span></div>
            <div><Typography.Text type="secondary">{t('适用范围', 'Applies to')}：</Typography.Text><span className="mono">{JSON.stringify(rule.applies_to)}</span></div>
            {it.details && <Details item={it} />}
          </Space>
        ) : <Details item={it} />
        return (
          <Collapse
            key={it.key + (it.rule_id ?? '')}
            ghost
            size="small"
            items={[{
              key: it.key,
              label: (
                <div style={{ display: 'flex', gap: 10, alignItems: 'baseline' }}>
                  <span>{statusIcon[it.status]}</span>
                  <span style={{ minWidth: 110, fontWeight: 500 }}>{it.title}</span>
                  <Typography.Text type="secondary" style={{ flex: 1 }}>{it.summary}</Typography.Text>
                  <Tag color={statusColor[it.status]}>{statusText[it.status]}</Tag>
                </div>
              ),
              children: evidence,
              showArrow: !!(it.details || rule),
              collapsible: it.details || rule ? undefined : 'disabled',
            }]}
          />
        )
      })}
    </div>
  )
  // 指纹匹配度是 (1 − 距离) × 100，真货受抽样波动影响也只有 70–85，不能套质量测试的分数线：颜色跟型号结论走
  const fingerprintStatus = r.items?.find((it) => it.key === 'fingerprint')?.status
  const color = isFingerprint
    ? ({ pass: '#52c41a', warn: '#faad14', fail: '#ff4d4f', info: '#1677ff' } as Record<string, string>)[fingerprintStatus ?? 'warn']
    : (r.score ?? 0) >= 85 ? '#52c41a' : (r.score ?? 0) >= 60 ? '#faad14' : '#ff4d4f'
  const m = r.metrics
  return (
    <div>
      <Row gutter={[24, 16]}>
        <Col xs={24} md={6} style={{ textAlign: 'center' }}>
          {r.probe_mode === 'fingerprint' && r.score != null && <div>{t('指纹匹配度', 'Fingerprint similarity')}</div>}
          {r.score == null ? <Tag>{v3 ? r.verdict || t('本次检测不评分', 'No score for this check') : t('本次检测不评分', 'No score for this check')}</Tag> : <Progress type="circle" percent={r.score} strokeColor={color} size={150} format={(p) => <span style={{ fontSize: 34, fontWeight: 600 }}>{p}%</span>} />}
          {isFingerprint && r.score != null && <div className="muted" style={{ fontSize: 12, marginTop: 6 }}>{t('同型号真货受抽样波动影响通常在 70–85，换成别的型号一般低于 55；以下方结论为准', 'The genuine model usually scores 70–85 due to sampling noise; other models usually score below 55. Go by the verdict below')}</div>}
          {!(v3 && r.score == null) && <Typography.Title level={5} style={{ marginTop: 12 }}>{r.verdict}</Typography.Title>}
          <div className="muted" style={{ fontSize: 13, lineHeight: 1.9 }}>
            <div>{dayjs(run.created_at).format('YYYY-MM-DD HH:mm')}</div>
            <div>{run.channel_name} · <span className="mono">{run.model}</span>{run.upstream_model !== run.model && <> ← <span className="mono">{run.upstream_model}</span></>}</div>
            <div>{r.mode === 'protocol' ? t('协议层检测，暂无官方样本', 'Protocol check, no baseline') : <>{t('对照', 'Baseline')} <span className="mono">{run.baseline}</span></>} · {isFingerprint ? t('模型指纹辨别', 'Model fingerprint') : t('渠道质量测试', 'Channel quality')} · {t('花费约', 'Cost ~')} {money(run.cost, 4)}</div>
            {r.protocol && <div>{t('走', 'Via')} <span className="mono">{{ responses: 'Responses', chat: 'Chat', messages: 'Messages' }[r.protocol]}</span>{r.probe_mode && <> · {r.disguise ? <>{t('完整伪装', 'Full client disguise')}{r.template && <> <span className="mono">{r.template}</span></>}</> : t('传输层伪装', 'Transport-level disguise')}</>}</div>}
            <div>{t('报告格式', 'Format')}：<span className="mono">{r.format_version || t('未记录', 'Unrecorded')}</span> · {t('规则版本', 'Rules')}：<span className="mono">{r.rule_version || t('未记录', 'Unrecorded')}</span> · {t('基准标识', 'Baseline ID')}：<span className="mono">{r.baseline_id || t('未记录', 'Unrecorded')}</span> · {t('所用 key', 'Key')}：<span className="mono">{r.channel_key_id || t('未记录', 'Unrecorded')}</span></div>
          </div>
        </Col>
        <Col xs={24} md={18}>
          {isLegacyReport(run) && <Tag color="orange" style={{ marginBottom: 12 }}>{t('旧规则', 'Legacy rules')}</Tag>}
          {(r.stop_reason || r.stop_message) && <Alert type="warning" showIcon style={{ marginBottom: 12 }} title={r.stop_message || stopReasonText(r.stop_reason)} description={r.stop_reason ? stopReasonText(r.stop_reason) : undefined} />}
          {v3 && r.counts && <div className="muted" style={{ marginBottom: 12 }}>{t(`计划 ${r.counts.planned} · 已发 ${r.counts.sent} · 完成 ${r.counts.completed} · 失败 ${r.counts.failed} · 跳过 ${r.counts.skipped}`, `Planned ${r.counts.planned} · Sent ${r.counts.sent} · Completed ${r.counts.completed} · Failed ${r.counts.failed} · Skipped ${r.counts.skipped}`)}</div>}
          {r.availability && <AvailabilityLine availability={r.availability} />}
          {r.stop_call_index != null && <div className="muted" style={{ marginBottom: 12 }}>{t(`中止于第 ${r.stop_call_index + 1} 个请求；已完成样本仍参与结论`, `Stopped at request ${r.stop_call_index + 1}; completed samples still contribute to the verdict`)}</div>}
          {v3 && !isFingerprint ? (r.blocks ?? []).map((block) => (
            <div key={block.key} style={{ marginBottom: 12 }}>
              <Typography.Text strong>{block.title}</Typography.Text>
              {block.verdict && <Typography.Text style={{ marginLeft: 8 }}>{block.verdict}</Typography.Text>}
              {list(block.items)}
            </div>
          )) : <>
            <Typography.Text strong>{t('检测项', 'Checks')}</Typography.Text>
            {list(r.items ?? [])}
            {!isFingerprint && <>
              <Typography.Text strong style={{ display: 'block', marginTop: 12 }}>{t('请求质量（不计分）', 'Request quality (not scored)')}</Typography.Text>
              {list(r.observations ?? [])}
            </>}
          </>}
          {v3 && (r.rules?.length ?? 0) > 0 && <Collapse style={{ marginTop: 12 }} items={[{
            key: 'rules',
            label: t(`规则清单（${r.rules!.length} 条，可展开看阈值和依据）`, `Rules (${r.rules!.length})`),
            children: r.rules!.map((rule) => (
              <div key={rule.id} style={{ marginBottom: 8 }}>
                <span className="mono">{rule.id}</span> · {rule.title} · {rule.state} · v{rule.version}
                <div className="mono" style={{ fontSize: 12 }}>{t('阈值', 'Thresholds')}：{JSON.stringify(rule.thresholds ?? {})}</div>
                <div className="mono" style={{ fontSize: 12 }}>{t('依据', 'Evidence')}：{JSON.stringify(rule.evidence)}</div>
                <div className="mono" style={{ fontSize: 12 }}>{t('来源', 'Source')}：{JSON.stringify(rule.source)}</div>
              </div>
            )),
          }]} />}
        </Col>
      </Row>
      <Row gutter={[12, 12]} style={{ marginTop: 16 }}>
        {[
          [t('首字延迟', 'First token'), v3 ? metricText(m.first_token_ms, m.ttft_samples, m.ttft_missing_reason, (n) => `${(n / 1000).toFixed(1)}s`, t) : { value: m.first_token_ms !== undefined ? `${(m.first_token_ms / 1000).toFixed(1)}s` : '—' }],
          [t('输出速度', 'Speed'), v3 ? (m.output_cps_samples !== undefined ? metricText(m.chars_per_sec, m.output_cps_samples, m.output_cps_missing_reason, (n) => `${n.toFixed(1)} char/s`, t) : metricText(m.tokens_per_sec, m.output_tps_samples, m.output_tps_missing_reason, (n) => `${n} tok/s`, t)) : { value: m.tokens_per_sec !== undefined ? `${m.tokens_per_sec} tok/s` : '—' }],
          [t('请求 / 失败', 'Requests / failed'), { value: `${m.requests} / ${m.errors}` }],
          [t('输入 tokens', 'Input tokens'), { value: tokens(m.input_tokens ?? 0) }],
          [t('输出 tokens', 'Output tokens'), { value: tokens(m.output_tokens ?? 0) }],
          [t('缓存读取', 'Cache read'), { value: tokens(m.cached_tokens ?? 0) }],
        ].map(([title, cell]) => {
          const { value, hint } = cell as MetricCell
          return (
            <Col xs={12} md={4} key={title as string}>
              <Tooltip title={hint}><Card size="small"><Statistic title={title as string} value={value} /></Card></Tooltip>
            </Col>
          )
        })}
      </Row>
      <Collapse
        style={{ marginTop: 16 }}
        items={[{
          key: 'calls',
          label: t(`请求明细（${r.calls.length} 个，可复核每道题的原文和回答）`, `Requests (${r.calls.length})`),
          children: (
            <>
              <Select allowClear placeholder={t('全部检测项', 'All checks')} style={{ width: 200, marginBottom: 8 }} value={item} onChange={setItem}
                options={[...new Set(r.calls.map((c) => c.item))].map((k) => ({ value: k, label: k }))} />
              <Table<Call>
                rowKey={(_, i) => String(i)}
                size="small"
                dataSource={calls}
                pagination={{ pageSize: 20, showSizeChanger: false }}
                scroll={{ x: 'max-content' }}
                columns={[
                  { title: t('检测项', 'Check'), dataIndex: 'item' },
                  { title: t('提示词', 'Prompt'), render: (_, c) => <Tooltip title={<pre style={{ whiteSpace: 'pre-wrap', margin: 0 }}>{(c.system ? `[system] ${c.system}\n` : '') + c.prompt}</pre>}><span>{short(c.prompt, 60)}</span></Tooltip> },
                  { title: t('回答', 'Answer'), render: (_, c) => c.error ? <Typography.Text type="danger">{short(c.error, 60)}</Typography.Text> : <Tooltip title={<pre style={{ whiteSpace: 'pre-wrap', margin: 0 }}>{c.text || JSON.stringify(c.tool_calls)}</pre>}><span>{short(showInvisible(c.text) || (c.tool_calls ? `→ ${c.tool_calls.map((x) => `${x.name}(${x.arguments})`).join(', ')}` : ''), 60)}</span></Tooltip> },
                  { title: t('输入 / 输出（推理）', 'In / out (reasoning)'), render: (_, c) => <span className="nowrap">{c.input_tokens} / {c.output_tokens}{c.reasoning_tokens ? `（${c.reasoning_tokens}）` : ''}</span> },
                  { title: t('响应编号', 'Response ID'), render: (_, c) => <span className="mono muted">{(c.id ?? '').slice(0, 14)}{c.service_tier ? ` · ${c.service_tier}` : ''}</span> },
                  { title: t('耗时', 'Time'), render: (_, c) => <span className="nowrap">{v3 && c.visible_first_ms != null ? `${t('首个可见正文', 'Visible first')} ${(c.visible_first_ms / 1000).toFixed(1)}s · ` : ''}{(c.total_ms / 1000).toFixed(1)}s</span> },
                ]}
              />
            </>
          ),
        }]}
      />
    </div>
  )
}

function Details({ item }: { item: Item }) {
  const { t } = useApp()
  const d = item.details ?? {}
  if (d.comparison && typeof d.comparison === 'object') {
    const cmp = d.comparison as { actual?: Record<string, unknown> | Record<string, unknown>[]; baseline?: Record<string, unknown> | Record<string, unknown>[]; reference?: Record<string, unknown>; long_prompt_pairs?: number; note?: string }
    const fmt = (x: unknown, unit = '') => typeof x === 'number' ? (Number.isInteger(x) ? String(x) : x.toFixed(2)) + unit : '—'
    const metrics = Array.isArray(cmp.actual) || Array.isArray(cmp.baseline) ? [] : [
      [t('短题首字中位数','Short TTFT median'), 'first_token_ms', ' ms'],
      [t('长题首字中位数','Long TTFT median'), 'long_first_token_ms', ' ms'],
      [t('正文速度中位数','Visible speed median'), 'chars_per_sec', ' char/s'],
      [t('公开分词器折算速度','Public tokenizer speed'), 'public_tokens_per_sec', ' tok/s'],
    ]
    const actual = cmp.actual as Record<string, unknown> | undefined
    const baseline = cmp.baseline as Record<string, unknown> | undefined
    const samples = Array.isArray(cmp.actual) ? cmp.actual : []
    const referenceSamples = Array.isArray(cmp.baseline) ? cmp.baseline : []
    return <Space direction="vertical" size={6} style={{width:'100%'}}>
      <Typography.Text type="secondary">{t('参考来源','Reference source')}：{String(cmp.reference?.source ?? '—')} · {String(cmp.reference?.model ?? '')} · {t('同题面长输出','Matched long prompts')} {cmp.long_prompt_pairs ?? 0}</Typography.Text>
      {metrics.length > 0 && <Table size="small" pagination={false} rowKey="metric" dataSource={metrics.map(([label,key,unit]) => ({metric:label,actual:fmt(actual?.[key],unit),reference:fmt(baseline?.[key],unit)}))} columns={[{title:t('指标','Metric'),dataIndex:'metric'},{title:t('实测','Measured'),dataIndex:'actual'},{title:t('参考','Reference'),dataIndex:'reference'}]}/>}
      {samples.length > 0 && <Table size="small" pagination={false} rowKey="prompt" dataSource={samples.map((x,i) => ({prompt:String(x.prompt ?? i), body_chars:x.body_chars,reported_minus_public_text:x.reported_minus_public_text,reference:referenceSamples.find(y => y.prompt===x.prompt)}))} columns={[
        {title:t('题目','Prompt'),render:(_,x)=><Tooltip title={x.prompt}>{short(x.prompt,36)}</Tooltip>},
        {title:t('实测 / 参考 正文字符','Measured / reference chars'),render:(_,x)=>fmt(x.body_chars)+' / '+fmt(x.reference?.body_chars)},
        {title:t('实测 / 参考 报数与公开分词差','Measured / reference usage gap'),render:(_,x)=>fmt(x.reported_minus_public_text)+' / '+fmt(x.reference?.reported_minus_public_text)}
      ]}/>}
      {cmp.note && <Typography.Text type="secondary">{cmp.note}</Typography.Text>}
    </Space>
  }
  if (Array.isArray(d.samples) && item.key === 'output_usage') {
    const samples = d.samples as { prompt?: string; body_chars?: number; output_tokens?: number; reasoning_tokens?: number; output_reported?: boolean; reasoning_reported?: boolean; reported_minus_public_text?: number; inconsistent_reported_usage?: boolean }[]
    return (
      <Table
        size="small"
        pagination={false}
        rowKey={(_, i) => String(i)}
        dataSource={samples}
        columns={[
          { title: t('题目', 'Prompt'), render: (_, x) => <Tooltip title={x.prompt}>{short(x.prompt ?? '—', 36)}</Tooltip> },
          { title: t('可见字符', 'Visible chars'), dataIndex: 'body_chars', render: (v) => v ?? '—' },
          { title: t('上报输出 / 推理', 'Reported out / reasoning'), render: (_, x) => `${x.output_reported ? x.output_tokens : '—'} / ${x.reasoning_reported ? x.reasoning_tokens : '—'}` },
          { title: t('报数与公开分词差', 'Usage minus public tokens'), dataIndex: 'reported_minus_public_text', render: (v) => typeof v === 'number' ? v : '—' },
        ]}
      />
    )
  }
  if (Array.isArray(d.ranking)) {
    const sessions = (d.sessions ?? []) as { session: number; nearest: string; odd: boolean; baseline_distance: number; ranking: { model: string; distance: number }[] }[]
    return (
      <Space direction="vertical" size={2}>
        <Typography.Text type="secondary">{t('和各官方型号的距离（越小越像）：', 'Distance to each official model (smaller is closer):')}</Typography.Text>
        {(d.ranking as { model: string; distance: number; prompts: number }[]).map((x) => (
          <span key={x.model} className="mono">{x.model}：{x.distance.toFixed(3)}（{x.prompts} {t('题', 'prompts')}）</span>
        ))}
        {sessions.length > 0 && <>
          <Typography.Text type="secondary" style={{ marginTop: 6 }}>{t('各会话单独看（号池按会话路由，每个会话可能打到不同上游）：', 'Per session (pools route by session):')}</Typography.Text>
          {sessions.map((x) => (
            <span key={x.session} style={{ color: x.odd ? '#ff4d4f' : undefined }}>
              {t(`会话 ${x.session}：最像`, `Session ${x.session}: closest to`)} <span className="mono">{x.nearest}</span>（{x.ranking[0].distance.toFixed(3)}）{x.odd && t('，明显不像对照型号', ', clearly not the baseline')}
            </span>
          ))}
        </>}
      </Space>
    )
  }
  if (Array.isArray(d.turns)) {
    return (
      <Space direction="vertical" size={2}>
        {(d.turns as { turn: number; previous_input: number; input: number; cached: number }[]).map((x) => (
          <span key={x.turn}>{t(`第 ${x.turn} 轮：上一轮共 ${x.previous_input} 个输入 token，这一轮命中缓存 ${x.cached}（这一轮输入 ${x.input}）`, `Turn ${x.turn}: previous input ${x.previous_input}, cached ${x.cached} (input ${x.input})`)}</span>
        ))}
      </Space>
    )
  }
  if (Array.isArray(d.chain_rows)) {
    const rows = d.chain_rows as { turn: number; input: number; cached: number; input_reported: boolean; cache_reported: boolean; issue?: string }[]
    const fc = d.fresh_session_control as { input?: number; cached?: number; input_reported?: boolean; cache_reported?: boolean; issue?: string } | undefined
    const hitText = (input: number | undefined, cached: number | undefined, inRep?: boolean, cacheRep?: boolean) =>
      inRep && cacheRep && input && input > 0 && cached !== undefined && cached >= 0
        ? `（${t('命中率', 'hit rate')} ${((cached * 100) / input).toFixed(1)}%）`
        : ''
    return (
      <Space direction="vertical" size={2}>
        {rows.map((row) => (
          <span key={row.turn}>{t(`第 ${row.turn} 轮`, `Turn ${row.turn}`)}：{t('输入', 'Input')} {row.input_reported ? row.input : '—'} · {t('缓存读取', 'Cache read')} {row.cache_reported ? row.cached : '—'}{row.turn > 1 && hitText(row.input, row.cached, row.input_reported, row.cache_reported)}{row.issue && ` · ${row.issue}`}</span>
        ))}
        {fc && (
          <span>
            {t('新会话对照', 'Fresh-session control')}：{t('输入', 'Input')} {fc.input_reported ? fc.input : '—'} · {t('缓存读取', 'Cache read')} {fc.cache_reported ? fc.cached : '—'}{fc.issue && ` · ${fc.issue}`}
          </span>
        )}
      </Space>
    )
  }
  if (Array.isArray(d.problems)) {
    return (
      <Space direction="vertical" size={2}>
        {(d.problems as { kind: string; answer: number; got?: string; correct?: boolean; error?: string; session?: number; effort_sent?: string; reasoning_tokens: number; reasoning_reported?: boolean; baseline_reasoning?: number; baseline_correct?: string; official_correct?: boolean; official_answer?: number | null; baseline_collected_on?: string }[]).map((p, i) => {
          const label = `${p.kind}${p.session === undefined ? '' : ` · ${t('会话', 'Session')} ${p.session}`}${p.effort_sent ? ` · ${p.effort_sent}` : ''}`
          if (p.error) return <span key={i}>{label} · {t('没测成', 'Incomplete')}（{short(p.error, 80)}）</span>
          const result = p.correct ? '✓' : p.session === undefined ? '✗' : t('答错', 'Incorrect')
          const usage = p.reasoning_reported === false ? t('用量不可核验', 'Usage unverified')
            : p.reasoning_reported && p.reasoning_tokens === 0 ? t('推理为 0', 'Zero reasoning tokens')
              : `${t('推理', 'reasoning')} ${p.reasoning_tokens}`
          return <span key={i}>{result} {label}：{t('标准答案', 'answer')} {p.answer}，{t('回答', 'got')} {short(p.got ?? '', 30) || '—'}；{usage}{p.official_correct !== undefined && <>；{t("官方同题", "Official same question")} {p.official_correct ? "✓" : "✗"} · {p.official_answer ?? "—"} ({p.baseline_collected_on})</>}{p.baseline_correct !== undefined && <>（{t('官方中位数', 'official median')} {p.baseline_reasoning}，{t('官方答对', 'official correct')} {p.baseline_correct}）</>}</span>
        })}
        {d.effort_low !== undefined && <span>{t('推理强度 low / high 的推理 token：', 'Reasoning tokens at low / high: ')}{String(d.effort_low)} / {String(d.effort_high)}</span>}
      </Space>
    )
  }
  return <pre style={{ margin: 0, whiteSpace: 'pre-wrap', fontSize: 12 }}>{JSON.stringify(d, null, 2)}</pre>
}

function short(s: string, n: number) {
  return s.length > n ? s.slice(0, n) + '…' : s
}

// 回答里的零宽字符显示出来，方便核对
function showInvisible(s: string) {
  return s.replace(/[\u200b\u200c\u200d\u2060\ufeff]/g, '⟨零宽⟩')
}
