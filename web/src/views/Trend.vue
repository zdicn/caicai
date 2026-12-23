<template>
  <div class="page-enter">
    <PageHeader title="走势图" :subtitle="modeHint">
      <template #actions>
        <el-radio-group v-model="mode" size="small" @change="onModeChange">
          <el-radio-button value="time">时间范围</el-radio-button>
          <el-radio-button value="issue">逐期明细</el-radio-button>
        </el-radio-group>
        <el-radio-group v-if="mode === 'time'" v-model="scope" size="small" @change="load">
          <el-radio-button value="year">当年</el-radio-button>
          <el-radio-button value="month">当月</el-radio-button>
          <el-radio-button value="recent30">近30期</el-radio-button>
          <el-radio-button value="recent100">近100期</el-radio-button>
          <el-radio-button value="day">当日</el-radio-button>
        </el-radio-group>
      </template>
    </PageHeader>

    <el-card>
      <div class="range-bar" v-if="mode === 'time' && timeResult">
        <span class="range-label">{{ timeResult.range_label }}</span>
        <span class="range-meta">按{{ timeResult.bucket_label }}聚合 · {{ timeResult.total_draws }} 期 · 数据截至 {{ timeResult.anchor_date }}</span>
      </div>

      <div v-if="mode === 'time' && scope === 'day' && timeResult" class="day-cards">
        <div class="metric" v-for="m in dayMetrics" :key="m.label">
          <div class="metric-label">{{ m.label }}</div>
          <div class="metric-value">{{ m.value }}</div>
          <div class="metric-sub">理论 {{ m.theory }} · 偏离 {{ m.delta }}</div>
        </div>
        <div class="day-note" v-if="!timeResult.points.length">{{ timeResult.range_label }}暂无开奖数据</div>
      </div>

      <ChartGuide :lead="guideLead" :items="guideItems" :note="guideNote" />
      <div ref="chartRef" v-show="!(mode === 'time' && scope === 'day')" style="height: 460px"></div>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import {ref, watch, onMounted, onBeforeUnmount, nextTick, computed} from 'vue'
import * as echarts from 'echarts'
import { api, type TrendResult, type TimeTrendResult } from '@/api'
import { useLotteryStore } from '@/stores/lottery'
import { useStatsCacheStore } from '@/stores/statsCache'
import { useChartTheme, tooltipStyle } from '@/composables/useChartTheme'
import PageHeader from '@/components/PageHeader.vue'
import ChartGuide, { type GuideItem } from '@/components/ChartGuide.vue'
import { PALETTE } from '@/utils/chartPalette'

const lotteryStore = useLotteryStore()
const statsCache = useStatsCacheStore()
const { getTheme, isDark } = useChartTheme()
const code = computed(() => lotteryStore.currentCode)
const mode = ref<'time' | 'issue'>('time')
const scope = ref<'year' | 'month' | 'recent30' | 'recent100' | 'day'>('year')
const chartRef = ref<HTMLElement>()
const timeResult = ref<TimeTrendResult | null>(null)
let chart: echarts.ECharts | null = null
let loadSeq = 0

const guideLead = computed(() =>
  mode.value === 'time'
    ? `仅按主球位统计：把选定范围内的开奖按「${timeResult.value?.bucket_label || '固定窗口'}」聚合成点，看平均值是围绕理论基线波动，还是持续偏离。`
    : `当前球位「${lotteryStore.currentPositionName}」：每个点代表某一期开出的一个号码；横轴是期号，纵轴是号码大小。`
)
const guideItems = computed<GuideItem[]>(() => {
  if (mode.value === 'issue') {
    return [
      { term: '一个点 = 一个号码', desc: '同一竖列对应同一期，点数即该球位每期取号数；上下位置是号码值。', swatch: { shape: 'dot', tone: 'accent' } },
      { term: '默认最近 30 期', desc: '拖动下方缩放条或横向滚动，可回看更早的开奖。' },
      { term: '球位选择', desc: `当前显示「${lotteryStore.currentPositionName}」，可在上方口径条切换主球位 / 副球位。` },
    ]
  }
  const t = timeResult.value?.theory
  return [
    { term: '平均和值 / 平均跨度', desc: '按左侧纵轴读数：和值＝主号相加，跨度＝最大号−最小号。', swatch: { shape: 'line', tone: 'accent' } },
    { term: '奇数占比 / 大号占比', desc: `按右侧纵轴读数；大号指大于中点号码的数。理论约 ${t ? (t.odd_mean * 100).toFixed(1) : '-'}% 奇、${t ? (t.big_mean * 100).toFixed(1) : '-'}% 大。`, swatch: { shape: 'line', tone: 'green' } },
    { term: '灰色虚线', desc: '四条理论基线，来自精确组合数学而非历史平均；贴近虚线＝与均匀随机一致。', swatch: { shape: 'dash', tone: 'text' } },
    { term: '悬停 n= 期数', desc: '每个点由若干期平均得到，鼠标悬停可看该点实际样本量。' },
  ]
})
const guideNote = computed(() =>
  mode.value === 'time'
    ? '每个点是多期平均，样本越少摆动越大；「当年 / 当月」只取当年当月，不铺全量历史。'
    : '这只是历史号码分布图，点与点之间没有因果或预测关系。'
)

const modeHint = computed(() =>
  mode.value === 'time'
    ? '仅主球位 · 按范围与固定期数窗口聚合：平均和值 / 平均跨度 / 奇数占比 / 大号占比，虚线为理论基线'
    : `${lotteryStore.currentPositionName} · 横轴为期号，默认显示最近 30 期；拖动下方缩放条可查看更早记录`
)

const dayMetrics = computed(() => {
  const p = timeResult.value?.points[0]
  const t = timeResult.value?.theory
  if (!p || !t) return []
  const pct = (v: number) => (v * 100).toFixed(1) + '%'
  const items = [
    { label: '和值', v: p.sum_avg, th: t.sum_mean, fmt: (x: number) => x.toFixed(1) },
    { label: '跨度', v: p.span_avg, th: t.span_mean, fmt: (x: number) => x.toFixed(1) },
    { label: '奇数占比', v: p.odd_ratio, th: t.odd_mean, fmt: pct },
    { label: '大号占比', v: p.big_ratio, th: t.big_mean, fmt: pct },
  ]
  return items.map((it) => ({
    label: it.label,
    value: it.fmt(it.v),
    theory: it.fmt(it.th),
    delta: (it.v - it.th >= 0 ? '+' : '') + it.fmt(it.v - it.th),
  }))
})

async function load() {
  const seq = ++loadSeq
  if (mode.value === 'time') {
    const res = await statsCache.fetch<TimeTrendResult>(
      'trendTime',
      { lottery_code: code.value, scope: scope.value },
      api.trendTime
    )
    if (seq !== loadSeq) return
    timeResult.value = res
    await nextTick()
    if (scope.value === 'day') {
      chart?.resize()
    } else {
      renderTimeChart(res)
    }
  } else {
    const res = await statsCache.fetch<TrendResult>('trend', { lottery_code: code.value }, api.trend)
    if (seq !== loadSeq) return
    timeResult.value = null
    await nextTick()
    renderIssueChart(res)
  }
}

function onModeChange() {
  load()
}

// ===== 时间范围聚合图：多指标折线 + 理论基线 =====
function renderTimeChart(res: TimeTrendResult) {
  if (!chartRef.value) return
  if (!chart) chart = echarts.init(chartRef.value)
  const theme = getTheme()
  const labels = res.points.map((p) => p.label)
  const t = res.theory
  const line = (name: string, yAxis: number) => ({
    name,
    yAxis,
    xAxis: 0,
    silent: true,
    symbol: 'none',
    lineStyle: { type: 'dashed' as const, width: 1, color: theme.textColor, opacity: 0.45 },
    label: { show: false },
  })

  if (res.points.length === 0) {
    chart.setOption({
      graphic: {
        type: 'text',
        left: 'center',
        top: 'middle',
        style: { text: `${res.range_label || '当前范围'}暂无开奖数据`, fill: theme.textColor, fontSize: 14 },
      },
    }, true)
    return
  }

  chart.setOption(
    {
      tooltip: {
        trigger: 'axis',
        ...tooltipStyle(isDark.value),
        formatter: (params: any) => {
          const idx = params[0]?.dataIndex ?? 0
          const n = res.points[idx]?.draws ?? 0
          return `${res.range_label} · ${params[0]?.axisValue ?? ''}（n=${n} 期）<br/>` +
            `<span style="color:${theme.textColor};opacity:.75">理论基线：和值 ${t.sum_mean} · 跨度 ${t.span_mean} · 奇数 ${(t.odd_mean * 100).toFixed(1)}% · 大号 ${(t.big_mean * 100).toFixed(1)}%</span><br/>` +
            params.filter((p: any) => !p.seriesName.includes('理论'))
              .map((p: any) => `${p.marker}${p.seriesName}：${p.seriesName.includes('占比') ? (p.value * 100).toFixed(1) + '%' : p.value}`)
              .join('<br/>')
        },
      },
      legend: { data: ['平均和值', '平均跨度', '奇数占比', '大号占比'], textStyle: { color: theme.textColor } },
      grid: { left: 50, right: 60, top: 40, bottom: res.points.length > 20 ? 70 : 45 },
      xAxis: {
        type: 'category',
        name: res.bucket_label,
        data: labels,
        axisLabel: { rotate: labels.length > 12 ? 45 : 0, color: theme.textColor },
        nameTextStyle: { color: theme.textColor },
      },
      yAxis: [
        { type: 'value', name: '和值/跨度', position: 'left', nameTextStyle: { color: theme.textColor }, axisLabel: { color: theme.textColor }, splitLine: { lineStyle: { color: theme.splitLineColor } } },
        { type: 'value', name: '占比', position: 'right', min: 0, max: 1, nameTextStyle: { color: theme.textColor }, axisLabel: { color: theme.textColor, formatter: (v: number) => (v * 100).toFixed(0) + '%' }, splitLine: { show: false } },
      ],
      dataZoom: res.points.length > 20 ? [
        { type: 'slider', start: 0, end: 100, height: 16, bottom: 20 },
        { type: 'inside' },
      ] : [],
      series: [
        { name: '平均和值', type: 'line', yAxisIndex: 0, smooth: true, showSymbol: true, symbolSize: 6, data: res.points.map((p) => p.sum_avg), itemStyle: { color: PALETTE.amber },
          markLine: { symbol: 'none', data: [line(`理论和值 ${t.sum_mean}`, 0)] } },
        { name: '平均跨度', type: 'line', yAxisIndex: 0, smooth: true, showSymbol: true, symbolSize: 6, data: res.points.map((p) => p.span_avg), itemStyle: { color: PALETTE.amberLight },
          markLine: { symbol: 'none', data: [line(`理论跨度 ${t.span_mean}`, 0)] } },
        { name: '奇数占比', type: 'line', yAxisIndex: 1, smooth: true, showSymbol: true, symbolSize: 6, data: res.points.map((p) => p.odd_ratio), itemStyle: { color: PALETTE.green },
          markLine: { symbol: 'none', data: [line(`理论奇数 ${(t.odd_mean * 100).toFixed(1)}%`, 1)] } },
        { name: '大号占比', type: 'line', yAxisIndex: 1, smooth: true, showSymbol: true, symbolSize: 6, data: res.points.map((p) => p.big_ratio), itemStyle: { color: PALETTE.red },
          markLine: { symbol: 'none', data: [line(`理论大号 ${(t.big_mean * 100).toFixed(1)}%`, 1)] } },
      ],
    },
    true
  )
}

// ===== 逐期明细图：散点（默认最近 30 期） =====
const RECENT_ISSUES = 30
function renderIssueChart(res: TrendResult) {
  if (!chartRef.value || !res) return
  if (!chart) chart = echarts.init(chartRef.value)
  const pos = res.positions[lotteryStore.position] || res.positions[0]
  if (!pos || pos.rows.length === 0) return

  const issues = pos.rows.map((r) => r.issue)
  const data: [number, number][] = []
  pos.rows.forEach((r, x) => {
    for (const n of r.numbers) data.push([x, n])
  })
  const start = Math.max(0, 100 - (RECENT_ISSUES / issues.length) * 100)

  chart.setOption(
    {
      tooltip: {
        trigger: 'item',
        ...tooltipStyle(isDark.value),
        formatter: (p: any) => `期号 ${issues[p.value[0]]}<br/>号码 ${p.value[1]}`,
      },
      grid: { left: 50, right: 20, top: 30, bottom: 70 },
      xAxis: { type: 'category', data: issues, axisLabel: { rotate: 45, color: getTheme().textColor } },
      yAxis: { type: 'value', name: '号码', min: pos.numbers[0], max: pos.numbers[pos.numbers.length - 1], nameTextStyle: { color: getTheme().textColor }, axisLabel: { color: getTheme().textColor }, splitLine: { lineStyle: { color: getTheme().splitLineColor } } },
      dataZoom: [
        { type: 'slider', start, end: 100, height: 16, bottom: 26 },
        { type: 'inside', start, end: 100 },
      ],
      series: [
        {
          type: 'scatter',
          symbolSize: 8,
          data,
          itemStyle: { color: PALETTE.amber },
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
})
</script>

<style scoped>
.range-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 6px 12px;
  margin-bottom: 8px;
  padding-left: 2px;
}
.range-label {
  font-size: var(--fs-lg);
  font-weight: 600;
  color: var(--color-text);
  font-variant-numeric: tabular-nums;
}
.range-meta {
  font-size: var(--fs-sm);
  color: var(--color-muted);
  font-variant-numeric: tabular-nums;
}
.day-cards {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-3);
  padding: var(--space-4) 0;
}
.metric {
  border: 1px solid var(--color-border);
  border-radius: var(--radius-md);
  padding: var(--space-3);
  font-variant-numeric: tabular-nums;
}
.metric-label { font-size: var(--fs-sm); color: var(--color-muted); }
.metric-value { font-size: var(--fs-2xl); font-weight: 600; color: var(--color-text); margin: var(--space-1) 0; }
.metric-sub { font-size: var(--fs-xs); color: var(--color-muted); }
.day-note { grid-column: 1 / -1; text-align: center; color: var(--color-muted); padding: var(--space-4); }
</style>
