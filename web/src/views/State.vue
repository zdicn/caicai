<template>
  <div class="page-enter">
    <PageHeader title="状态走线" :subtitle="`${lotteryStore.currentPositionName} · 真实逐期数据走线 · 精确理论噪声带 · 当前状态读数`">
      <template #actions>
        <el-radio-group v-if="!isSecondary" v-model="metric" size="small" @change="render">
          <el-radio-button v-for="m in METRICS" :key="m.key" :value="m.key">{{ m.label }}</el-radio-button>
        </el-radio-group>
        <el-select v-model="limit" size="small" style="width: 108px" @change="load">
          <el-option :value="30" label="近 30 期" />
          <el-option :value="60" label="近 60 期" />
          <el-option :value="100" label="近 100 期" />
          <el-option :value="200" label="近 200 期" />
        </el-select>
      </template>
    </PageHeader>

    <el-card style="margin-bottom: 16px">
      <div class="state-strip" v-if="data">
        <div class="state-head">
          <span class="state-issue">最新 {{ data.current.issue }} · {{ data.current.date }}</span>
          <span class="state-meta">{{ data.from }} ~ {{ data.to }} · 显示 {{ data.shown }} / {{ data.total_draws }} 期 · 区间 {{ windowStore.current.label }}</span>
        </div>
        <div class="state-grid" :class="{ 'state-grid--single': isSecondary }">
          <div v-for="m in metrics" :key="m.key" class="state-box" :class="{ 'is-active': metric === m.key }" @click="metric = m.key; render()">
            <div class="state-label">{{ m.label }} <span class="state-tag" :class="statusClass(zOf(data.current, m))">{{ statusText(zOf(data.current, m)) }}</span></div>
            <div class="state-value">{{ valueOf(data.current, m) }} <span class="state-z">Z {{ fmt(zOf(data.current, m)) }}</span></div>
            <div class="state-sub">理论 {{ fmt(meanOf(data, m), 1) }} ± {{ fmt(sigmaOf(data, m), 2) }}</div>
          </div>
        </div>
      </div>
    </el-card>

    <el-card style="margin-bottom: 16px">
      <template #header>
        <span>{{ activeMetric.label }} · 逐期真实值与理论噪声带</span>
      </template>
      <div ref="chartRef" style="height: 400px" v-loading="loading"></div>
      <ChartGuide
        :lead="`把每期真实的${activeMetric.label}画成一条线，再套上「纯随机应该长什么样」的理论噪声带，用来看当前处在正常波动还是明显偏离。`"
        :items="[
          { term: '实线（琥珀）', desc: `每期实际开奖的${activeMetric.label}，从左到右按时间推进。`, swatch: { shape: 'line', tone: 'accent' } },
          { term: '绿虚线', desc: '精确理论均值，纯随机时的中心位置。', swatch: { shape: 'dash', tone: 'green' } },
          { term: '灰 / 红虚线', desc: '±1σ（常见波动边界）与 ±2σ（极端边界）；σ 是标准差，越窄表示理论波动越小。', swatch: { shape: 'dash', tone: 'text' } },
          { term: '蓝线', desc: '最近 10 期滚动均值，用来抹平单期抖动看短期中心是否漂移。', swatch: { shape: 'line', tone: 'blue' } },
          { term: '红点', desc: '|Z|&gt;2 的极端期。Z＝(实际值−理论均值)÷σ，即偏离了多少个标准差。', swatch: { shape: 'dot', tone: 'hot' } },
        ]"
        :note="isSecondary ? '当前按所选副球位逐期走线，理论噪声带由均匀抽号精确推导；统计区间在页面顶部切换。此页只描述当前状态，不含预测。' : '顶部四个状态卡可直接点击切换主指标；统计区间在页面顶部切换。此页只描述当前状态，不含预测。'"
      />
    </el-card>

    <el-card>
      <template #header><span>近 {{ data?.shown ?? limit }} 期状态摘要</span></template>
      <div class="summary-grid" v-if="data">
        <div v-for="m in metrics" :key="m.key" class="summary-box">
          <div class="summary-label">{{ m.label }}均值</div>
          <div class="summary-value">{{ fmt(avgOf(data, m), 2) }}</div>
          <div class="summary-sub">均值 Z {{ fmt(avgZOf(data, m)) }} · 理论 {{ fmt(meanOf(data, m), 1) }}</div>
        </div>
        <div class="summary-box">
          <div class="summary-label">超 ±1σ / ±2σ</div>
          <div class="summary-value">{{ data.summary.beyond_1 }} / {{ data.summary.beyond_2 }}</div>
          <div class="summary-sub">{{ isSecondary ? '开奖号码越界期数（期）' : '四项中至少一项越界（期）' }}</div>
        </div>
        <div class="summary-box">
          <div class="summary-label">当前连续偏离</div>
          <div class="summary-value">{{ data.summary.streak }}</div>
          <div class="summary-sub">连续至少一项 |Z|&gt;1（期）· 峰值 {{ fmt(data.summary.streak_z) }}σ</div>
        </div>
      </div>
      <div class="hint" v-if="!isSecondary">
        单期 |Z|≤1 视为正常波动，1~2 为偏离，&gt;2 为极端；四项并行观测时单期至少一项越过 ±1σ 属常见（实测约 60%~80%），
        应以超 ±2σ 期数与窗口均值 Z 判断整体偏离，而非盯单期标签。均值 Z 已按 √n 折算，只描述当前状态，不含预测。
      </div>
      <div class="hint" v-else>
        单期 |Z|≤1 视为正常波动，1~2 为偏离，&gt;2 为极端。{{ secondaryTheoryHint }}
        均值 Z 已按 √n 折算，只描述当前状态，不含预测。
      </div>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import * as echarts from 'echarts'
import { api, type StateResult, type StatsResult, type TrendResult } from '@/api'
import { useLotteryStore } from '@/stores/lottery'
import { useStatsWindowStore } from '@/stores/statsWindow'
import { useStatsCacheStore } from '@/stores/statsCache'
import { useChartTheme, tooltipStyle } from '@/composables/useChartTheme'
import PageHeader from '@/components/PageHeader.vue'
import ChartGuide from '@/components/ChartGuide.vue'
import { PALETTE } from '@/utils/chartPalette'

type MetricKey = 'sum' | 'span' | 'odd' | 'big'
const METRICS: { key: MetricKey; label: string }[] = [
  { key: 'sum', label: '和值' },
  { key: 'span', label: '跨度' },
  { key: 'odd', label: '奇数数' },
  { key: 'big', label: '大号数' },
]

const lotteryStore = useLotteryStore()
const windowStore = useStatsWindowStore()
const statsCache = useStatsCacheStore()
const { getTheme, isDark } = useChartTheme()
const code = computed(() => lotteryStore.currentCode)
const isSecondary = computed(() => lotteryStore.position > 0)
const metrics = computed(() => (isSecondary.value ? [{ key: 'sum' as MetricKey, label: '开奖号码' }] : METRICS))
const chartRef = ref<HTMLElement>()
const metric = ref<MetricKey>('sum')
const limit = ref(100)
const data = ref<StateResult | null>(null)
const loading = ref(false)
const activeMetric = computed(() => metrics.value.find((m) => m.key === metric.value) || metrics.value[0])
const secondaryTheoryHint = computed(() => {
  const s = lotteryStore.current?.balls?.[lotteryStore.position]
  if (!s) return ''
  const N = s.max - s.min + 1
  const mu = (s.min + s.max) / 2
  const sigma = N > 1 ? Math.sqrt(((N * N - 1) / 12) * ((N - s.count) / (N - 1)) / s.count) : 0
  return `理论均值与噪声带按均匀抽号精确推导（${s.name} ${s.min}~${s.max} 每期取 ${s.count} 个：μ=${mu.toFixed(1)}、σ=${sigma.toFixed(2)}）；`
})
let chart: echarts.ECharts | null = null
let loadSeq = 0

const valueOf = (p: any, m: { key: MetricKey }) => p[m.key]
const zOf = (p: any, m: { key: MetricKey }) => p[`${m.key}_z`]
const meanOf = (d: StateResult, m: { key: MetricKey }) => d.theory[`${m.key}_mean`]
const sigmaOf = (d: StateResult, m: { key: MetricKey }) => d.theory[`${m.key}_sigma`]
const avgOf = (d: StateResult, m: { key: MetricKey }) => d.summary[`${m.key}_avg`]
const avgZOf = (d: StateResult, m: { key: MetricKey }) => d.summary[`${m.key}_z`]
const fmt = (v: number | undefined, digits = 2) => (v === undefined || v === null ? '-' : v.toFixed(digits))
const statusText = (z: number) => (Math.abs(z) > 2 ? '极端' : Math.abs(z) > 1 ? '偏离' : '正常')
const statusClass = (z: number) => (Math.abs(z) > 2 ? 'tag-extreme' : Math.abs(z) > 1 ? 'tag-deviate' : 'tag-normal')

async function load() {
  if (!code.value) return
  const seq = ++loadSeq
  loading.value = true
  try {
    if (isSecondary.value) {
      data.value = await loadSecondary(seq)
    } else {
      const res = await statsCache.fetch('state', { lottery_code: code.value, limit: limit.value }, (p) => api.state(p))
      if (seq !== loadSeq) return
      data.value = res
    }
    if (seq === loadSeq) render()
  } finally {
    if (seq === loadSeq) loading.value = false
  }
}

/** 副球位（蓝球/后区/特别号/各位）：按该球位逐期开奖号码均值走线，噪声带由均匀抽号精确推导 */
async function loadSecondary(seq: number): Promise<StateResult | null> {
  const pos = lotteryStore.position
  const spec = lotteryStore.current?.balls?.[pos]
  if (!spec) return null
  const [tr, fq] = await Promise.all([
    statsCache.fetch<TrendResult>('trend', { lottery_code: code.value }, api.trend),
    statsCache.fetch<StatsResult>('frequency', { lottery_code: code.value, position: pos }, api.frequency),
  ])
  if (seq !== loadSeq) return null
  const N = spec.max - spec.min + 1
  const c = spec.count
  const mu = (spec.min + spec.max) / 2
  const sigma = N > 1 ? Math.sqrt(((N * N - 1) / 12) * ((N - c) / (N - 1)) / c) : 0
  const zOfVal = (v: number) => (sigma > 0 ? +((v - mu) / sigma).toFixed(3) : 0)
  const rows = (tr.positions[pos]?.rows || []).slice(-limit.value)
  const points = rows.map((r) => {
    const avg = r.numbers.length ? r.numbers.reduce((a, b) => a + b, 0) / r.numbers.length : mu
    const v = +avg.toFixed(2)
    return { issue: r.issue, date: r.date, sum: v, span: 0, odd: 0, big: 0, sum_z: zOfVal(v), span_z: 0, odd_z: 0, big_z: 0 }
  })
  if (!points.length) return null
  const n = points.length
  const avg = points.reduce((a, p) => a + p.sum, 0) / n
  const meanZ = sigma > 0 ? +((avg - mu) / (sigma / Math.sqrt(n))).toFixed(3) : 0
  let streak = 0
  let streakZ = 0
  for (let i = n - 1; i >= 0; i--) {
    const z = Math.abs(points[i].sum_z)
    if (z <= 1) break
    streak++
    if (streak === 1) streakZ = z
  }
  return {
    lottery_code: code.value,
    window: '',
    limit: limit.value,
    total_draws: fq.total_draws,
    shown: n,
    from: points[0].date,
    to: points[n - 1].date,
    theory: { sum_mean: +mu.toFixed(3), sum_sigma: +sigma.toFixed(3), span_mean: 0, span_sigma: 0, odd_mean: 0, odd_sigma: 0, big_mean: 0, big_sigma: 0 },
    points,
    current: points[n - 1],
    summary: {
      sum_avg: +avg.toFixed(2), span_avg: 0, odd_avg: 0, big_avg: 0,
      sum_z: meanZ, span_z: 0, odd_z: 0, big_z: 0,
      beyond_1: points.filter((p) => Math.abs(p.sum_z) > 1).length,
      beyond_2: points.filter((p) => Math.abs(p.sum_z) > 2).length,
      streak,
      streak_z: +streakZ.toFixed(3),
    },
  }
}

function render() {
  if (!chartRef.value || !data.value) return
  if (!chart) chart = echarts.init(chartRef.value)
  const d = data.value
  const m = activeMetric.value
  const mean = meanOf(d, m)
  const sigma = sigmaOf(d, m)
  const theme = getTheme()
  const issues = d.points.map((p) => p.issue)
  const values = d.points.map((p) => valueOf(p, m))
  const zs = d.points.map((p) => zOf(p, m))
  // 10 期滚动均值
  const roll = values.map((_, i) => {
    const lo = Math.max(0, i - 9)
    const seg = values.slice(lo, i + 1)
    return +(seg.reduce((a, b) => a + b, 0) / seg.length).toFixed(2)
  })
  // |Z|>2 高亮点
  const outliers = d.points
    .map((p, i) => ({ p, i, z: zs[i] }))
    .filter((x) => Math.abs(x.z) > 2)
    .map((x) => [issues[x.i], valueOf(x.p, m)])

  const line = (y: number, label: string, color: string, width = 1) => ({
    yAxis: y,
    name: label,
    lineStyle: { color, type: 'dashed' as const, width },
    label: { show: false },
  })

  chart.setOption(
    {
      tooltip: {
        trigger: 'axis',
        ...tooltipStyle(isDark.value),
        formatter: (params: any) => {
          const i = params[0]?.dataIndex ?? 0
          const p = d.points[i]
          if (!p) return ''
          const z = zs[i]
          return `${p.issue} · ${p.date}<br/>${m.label} <b>${valueOf(p, m)}</b> · 理论 ${fmt(mean, 1)} ± ${fmt(sigma, 2)}<br/>Z = ${fmt(z)}（${statusText(z)}）`
        },
      },
      grid: { left: 56, right: 20, top: 24, bottom: 58 },
      xAxis: {
        type: 'category',
        data: issues,
        axisLabel: { rotate: 45, color: theme.textColor, fontSize: 11 },
        axisLine: { lineStyle: { color: theme.splitLineColor } },
      },
      yAxis: {
        type: 'value',
        name: m.label,
        nameTextStyle: { color: theme.textColor },
        axisLabel: { color: theme.textColor },
        splitLine: { lineStyle: { color: theme.splitLineColor } },
      },
      dataZoom: [
        { type: 'slider', height: 16, bottom: 18, borderColor: theme.splitLineColor },
        { type: 'inside' },
      ],
      series: [
        {
          name: m.label,
          type: 'line',
          data: values,
          showSymbol: false,
          lineStyle: { color: PALETTE.amber, width: 1.8 },
          itemStyle: { color: PALETTE.amber },
          markLine: {
            silent: true,
            symbol: 'none',
            data: [
              line(mean + 2 * sigma, '+2σ', PALETTE.red),
              line(mean + sigma, '+1σ', PALETTE.neutral),
              line(mean, '理论均值', PALETTE.green, 1.5),
              line(mean - sigma, '-1σ', PALETTE.neutral),
              line(mean - 2 * sigma, '-2σ', PALETTE.red),
            ],
          },
        },
        {
          name: '10期均值',
          type: 'line',
          data: roll,
          showSymbol: false,
          lineStyle: { color: PALETTE.blue, width: 1.5 },
          itemStyle: { color: PALETTE.blue },
        },
        {
          name: '极端期',
          type: 'scatter',
          data: outliers,
          symbolSize: 8,
          itemStyle: { color: PALETTE.red },
          tooltip: { show: false },
        },
      ],
    },
    true
  )
}

function onResize() { chart?.resize() }
onMounted(async () => {
  await lotteryStore.load()
  load()
  window.addEventListener('resize', onResize)
})
watch([code, () => lotteryStore.position], () => load())
onBeforeUnmount(() => {
  window.removeEventListener('resize', onResize)
  chart?.dispose()
  chart = null
})
</script>

<style scoped>
.state-strip { display: flex; flex-direction: column; gap: 12px; }
.state-head { display: flex; flex-wrap: wrap; align-items: baseline; gap: 6px 14px; }
.state-issue { font-size: 15px; font-weight: 600; color: var(--color-text); font-variant-numeric: tabular-nums; }
.state-meta { font-size: 12px; color: var(--color-muted); font-variant-numeric: tabular-nums; }
.state-grid { display: grid; grid-template-columns: repeat(4, 1fr); gap: 12px; }
.state-grid--single { grid-template-columns: minmax(220px, 320px); }
.state-box {
  padding: 12px 14px;
  border: 1px solid var(--color-border);
  border-radius: 6px;
  background: var(--color-surface);
  cursor: pointer;
  transition: border-color 0.15s;
}
.state-box.is-active { border-color: var(--color-accent); }
.state-label { font-size: 12px; color: var(--color-muted); display: flex; justify-content: space-between; align-items: center; }
.state-tag { font-size: 11px; padding: 1px 6px; border-radius: 3px; }
.tag-normal { color: var(--color-good); background: rgba(46, 158, 91, 0.12); }
.tag-deviate { color: var(--color-accent); background: var(--color-accent-soft); }
.tag-extreme { color: var(--color-danger); background: rgba(214, 69, 69, 0.12); }
.state-value { font-size: 22px; font-weight: 600; margin-top: 6px; color: var(--color-text); font-variant-numeric: tabular-nums; }
.state-z { font-size: 12px; font-weight: 400; color: var(--color-muted); margin-left: 4px; }
.state-sub { font-size: 11px; color: var(--color-muted); margin-top: 4px; font-variant-numeric: tabular-nums; }
.summary-grid { display: grid; grid-template-columns: repeat(6, 1fr); gap: 12px; }
.summary-box { border: 1px solid var(--color-border); border-radius: 6px; padding: 10px 12px; }
.summary-label { font-size: 12px; color: var(--color-muted); }
.summary-value { font-size: 20px; font-weight: 600; margin-top: 4px; color: var(--color-text); font-variant-numeric: tabular-nums; }
.summary-sub { font-size: 11px; color: var(--color-muted); margin-top: 4px; font-variant-numeric: tabular-nums; }
.hint { font-size: 12px; color: var(--color-muted); line-height: 1.7; margin-top: 12px; }
@media (max-width: 1100px) { .summary-grid { grid-template-columns: repeat(3, 1fr); } }
@media (max-width: 900px) { .state-grid { grid-template-columns: repeat(2, 1fr); } }
@media (max-width: 600px) {
  .state-grid { grid-template-columns: 1fr; }
  .summary-grid { grid-template-columns: repeat(2, 1fr); }
}
</style>
