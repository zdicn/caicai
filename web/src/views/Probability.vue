<template>
  <div class="page-enter">
    <PageHeader title="科学概率" :subtitle="`${lotteryStore.currentPositionName} · 卡方检验 / 偏离度 / 滚动出现率`" />

    <!-- 卡方检验 -->
    <el-card style="margin-bottom: 16px">
      <template #header>
        <div class="card-header">
          <span>随机性检验（卡方拟合优度 · {{ lotteryStore.currentPositionName }}）</span>
        </div>
      </template>
      <el-row :gutter="16">
        <el-col :span="6">
          <div class="stat-box">
            <div class="stat-label">卡方值 χ²</div>
            <div class="stat-value">{{ chisq?.chi_sq?.toFixed(2) ?? '-' }}</div>
          </div>
        </el-col>
        <el-col :span="6">
          <div class="stat-box">
            <div class="stat-label">自由度 df</div>
            <div class="stat-value">{{ chisq?.df ?? '-' }}</div>
          </div>
        </el-col>
        <el-col :span="6">
          <div class="stat-box">
            <div class="stat-label">p 值</div>
            <div class="stat-value" :style="{ color: pColor }">{{ chisq?.p_value?.toFixed(4) ?? '-' }}</div>
          </div>
        </el-col>
        <el-col :span="6">
          <div class="stat-box">
            <div class="stat-label">每号期望次数</div>
            <div class="stat-value">{{ chisq?.expected?.toFixed(2) ?? '-' }}</div>
          </div>
        </el-col>
      </el-row>
      <el-alert
        v-if="chisq"
        :title="chisq.conclusion"
        :type="chisq.p_value < 0.05 ? 'warning' : 'success'"
        :closable="false"
        style="margin-top: 12px"
      />
      <div v-if="chisq" class="hint">
        <b>通俗解读</b>：如果每个号码机会均等，实际出现次数仍会有波动。χ² 衡量「实际波动有多大」，p 值表示「纯靠随机也能出现这么大波动的概率」。
        p ≥ 0.05 属于正常波动；p &lt; 0.05 才值得留意。Z 分数＝该号偏离理论期望多少个标准差，|Z|≤1 正常、1~2 偏离、&gt;2 极端。
        公式：χ² = Σ(观测-期望)²/期望，df = 号码数-1。样本量较小时检验力有限，结论仅供参考。
      </div>
      <el-table v-if="chisq" :data="chisq.balls" size="small" style="margin-top: 12px" max-height="280">
        <el-table-column prop="number" label="号码" width="80" />
        <el-table-column prop="count" label="观测次数" width="100" />
        <el-table-column prop="expected" label="期望次数" width="100" />
        <el-table-column prop="deviation" label="偏离" width="100" />
        <el-table-column prop="z_score" label="Z 分数" width="100" />
        <el-table-column label="偏离程度">
          <template #default="{ row }">
            <el-progress :percentage="Math.min(Math.abs(row.z_score) * 20, 100)" :stroke-width="10" :show-text="false" :color="zColor(row.z_score)" />
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 号码偏离度 -->
    <el-card style="margin-bottom: 16px">
      <template #header><span>号码偏离度（观测 / 期望 · {{ lotteryStore.currentPositionName }}）</span></template>
      <ChartGuide
        lead="每根柱是「实际出现次数 ÷ 均匀随机应有的次数」。柱子在虚线 1.0 上表示与理论一致，越高越偏热，越低越偏冷。"
        :items="[
          { term: '红 / 琥珀 / 灰', desc: '热（>1.2）/ 温（0.8~1.2）/ 冷（<0.8）。', swatch: { shape: 'bar', tone: 'hot' } },
          { term: '期望线 1.0', desc: '完全均匀时所有号码都应落在这一条线上；实际柱高围绕它上下波动属正常。', swatch: { shape: 'dash', tone: 'text' } },
        ]"
        note="偏离度是过去多少期的累计结果，不代表下期倾向。"
      />
      <div ref="devChartRef" style="height: 320px"></div>
    </el-card>

    <!-- 滚动出现率 -->
    <el-card style="margin-bottom: 16px">
      <template #header><span>滚动窗口出现率（{{ lotteryStore.currentPositionName }} · 窗口 {{ rolling?.window_size }} 期）</span></template>
      <ChartGuide
        :lead="`每条线跟踪一个号码在「最近 ${rolling?.window_size ?? '-'} 期」里出现的比例，横轴从左到右按时间推进。曲线上扬＝这段时间变频繁，下行＝变稀疏。`"
        :items="[
          { term: '纵轴出现率', desc: `最近 ${rolling?.window_size ?? '-'} 期中该号出现的期数 ÷ ${rolling?.window_size ?? '-'}；例如 0.30 表示每 10 期约出现 3 期。` },
          { term: '只画前 12 个号码', desc: '为避免曲线过密，图中仅展示按号码顺序的前 12 个；完整数据可用「频率统计」页查看。' },
        ]"
        note="滚动曲线只反映近期窗口变化，短期起伏多属随机噪声，不宜据此判定「走势」。"
      />
      <div ref="rollChartRef" style="height: 320px"></div>
    </el-card>

    <!-- 和值/跨度 -->
    <el-card>
      <template #header><span>和值 / 跨度分布（主球位 · 对比理论）</span></template>
      <ChartGuide
        lead="仅按主球位计算：把每期主号码的和值、跨度（最大号−最小号）按 10 个号分桶，统计各区间出现过多少期。正常应呈「中间高、两端低」的钟形。"
        :items="[
          { term: '横轴', desc: '区间分桶，如 100-109 表示和值在 100 到 109 之间；纵轴是该区间出现的期数。' },
          { term: '竖虚线', desc: '精确理论均值所在的桶，用来直观看出实际分布是否围绕理论中心。', swatch: { shape: 'dash', tone: 'text' } },
          { term: '和值 / 跨度', desc: '和值＝本期主号相加；跨度＝最大号减最小号，反映号码拉开的距离。' },
        ]"
        note="理论均值由号码范围和每期开出个数直接推导，不依赖历史样本。"
      />
      <el-row :gutter="16">
        <el-col :span="8">
          <div class="stat-box">
            <div class="stat-label">实际和值均值</div>
            <div class="stat-value">{{ sumdist?.sum_mean?.toFixed(2) ?? '-' }}</div>
          </div>
        </el-col>
        <el-col :span="8">
          <div class="stat-box">
            <div class="stat-label">理论和值均值</div>
            <div class="stat-value">{{ sumdist?.sum_theoret?.toFixed(2) ?? '-' }}</div>
          </div>
        </el-col>
        <el-col :span="8">
          <div class="stat-box">
            <div class="stat-label">跨度均值 ± 标准差</div>
            <div class="stat-value">{{ sumdist?.span_mean?.toFixed(2) ?? '-' }} ± {{ sumdist?.span_std?.toFixed(2) ?? '-' }}</div>
          </div>
        </el-col>
      </el-row>
      <el-row :gutter="16" style="margin-top: 16px">
        <el-col :span="12"><div ref="sumChartRef" style="height: 300px"></div></el-col>
        <el-col :span="12"><div ref="spanChartRef" style="height: 300px"></div></el-col>
      </el-row>
      <div class="hint">理论公式：和值均值 = 主号码个数 × (最小号 + 最大号) / 2；跨度均值 = (主号个数−1) × (号码总数+1) ÷ (主号个数+1)。实际均值接近理论值说明号码分布均匀。</div>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { ref, watch, onMounted, onBeforeUnmount, nextTick, computed } from 'vue'
import * as echarts from 'echarts'
import { api, type ChiSquareResult, type DeviationResult, type RollingResult, type SumDistResult } from '@/api'
import { useLotteryStore } from '@/stores/lottery'
import { useStatsCacheStore } from '@/stores/statsCache'
import { useChartTheme, tooltipStyle } from '@/composables/useChartTheme'
import PageHeader from '@/components/PageHeader.vue'
import ChartGuide from '@/components/ChartGuide.vue'
import { PALETTE } from '@/utils/chartPalette'

const lotteryStore = useLotteryStore()
const statsCache = useStatsCacheStore()
const { getTheme, isDark } = useChartTheme()

const code = computed(() => lotteryStore.currentCode)
const chisq = ref<ChiSquareResult | null>(null)
const devResult = ref<DeviationResult | null>(null)
const rolling = ref<RollingResult | null>(null)
const sumdist = ref<SumDistResult | null>(null)

const devChartRef = ref<HTMLElement>()
const rollChartRef = ref<HTMLElement>()
const sumChartRef = ref<HTMLElement>()
const spanChartRef = ref<HTMLElement>()
let devChart: echarts.ECharts | null = null
let rollChart: echarts.ECharts | null = null
let sumChart: echarts.ECharts | null = null
let spanChart: echarts.ECharts | null = null

const pColor = computed(() => {
  if (!chisq.value) return ''
  return chisq.value.p_value < 0.05 ? PALETTE.amberLight : PALETTE.green
})

/** 精确理论跨度均值 E[span]=(k-1)(N+1)/(k+1)，仅用于画分桶参考线 */
const theorySpanMean = computed(() => {
  const s = lotteryStore.current?.balls?.[0]
  if (!s) return 0
  const N = s.max - s.min + 1
  return (s.count - 1) * (N + 1) / (s.count + 1)
})
const bucketLabel = (v: number) => {
  const lo = Math.floor(v / 10) * 10
  return `${lo}-${lo + 9}`
}
const theoryLine = (v: number) => ({
  silent: true,
  symbol: 'none',
  lineStyle: { color: getTheme().textColor, type: 'dashed' as const, width: 1, opacity: 0.55 },
  label: { show: true, formatter: `理论 ${v.toFixed(1)}`, color: getTheme().textColor, fontSize: 11 },
  data: [{ xAxis: bucketLabel(v) }],
})

function zColor(z: number) {
  const a = Math.abs(z)
  if (a >= 2) return PALETTE.red
  if (a >= 1) return PALETTE.amberLight
  return PALETTE.neutral
}

async function load() {
  const params = { lottery_code: code.value, position: lotteryStore.position }
  const [c, d, r, s] = await Promise.all([
    statsCache.fetch<ChiSquareResult>('chisq', params, api.chisq),
    statsCache.fetch<DeviationResult>('deviation', params, api.deviation),
    statsCache.fetch<RollingResult>('rolling', params, api.rolling),
    statsCache.fetch<SumDistResult>('sumdist', { lottery_code: code.value }, api.sumdist),
  ])
  chisq.value = c
  devResult.value = d
  rolling.value = r
  sumdist.value = s
  await nextTick()
  render()
}

function axisStyle() {
  const t = getTheme()
  return { axisLabel: { color: t.textColor }, axisLine: { lineStyle: { color: t.axisLineColor } }, splitLine: { lineStyle: { color: t.splitLineColor } } }
}

function renderDev() {
  if (!devChartRef.value || !devResult.value) return
  const t = getTheme()
  if (!devChart) devChart = echarts.init(devChartRef.value)
  const balls = devResult.value.balls
  devChart.setOption({
    tooltip: { trigger: 'axis', ...tooltipStyle(isDark.value) },
    grid: { left: 50, right: 20, top: 30, bottom: 40 },
    xAxis: { type: 'category', data: balls.map((b) => b.number), ...axisStyle() },
    yAxis: { type: 'value', name: '观测/期望', ...axisStyle() },
    series: [{
      type: 'bar',
      data: balls.map((b) => ({ value: b.ratio, itemStyle: { color: b.heat_level === 'hot' ? PALETTE.red : b.heat_level === 'cold' ? PALETTE.neutral : PALETTE.amber } })),
      markLine: { data: [{ yAxis: 1, name: '期望' }], lineStyle: { color: PALETTE.amberLight, type: 'dashed' }, symbol: 'none' },
    }],
  }), true
}

function renderRoll() {
  if (!rollChartRef.value || !rolling.value) return
  const t = getTheme()
  if (!rollChart) rollChart = echarts.init(rollChartRef.value)
  const balls = rolling.value.balls
  // 只展示前 12 个号码的滚动率，避免图太密
  const shown = balls.slice(0, 12)
  const series = shown.map((b) => ({
    name: String(b.number).padStart(2, '0'),
    type: 'line',
    data: b.rates,
    smooth: true,
    symbol: 'none',
    lineStyle: { width: 1.5 },
  }))
  rollChart.setOption({
    tooltip: { trigger: 'axis', ...tooltipStyle(isDark.value) },
    legend: { type: 'scroll', data: series.map((s) => s.name), top: 0 },
    grid: { left: 50, right: 20, top: 40, bottom: 40 },
    xAxis: { type: 'category', data: shown[0]?.rates.map((_, i) => `期${i + 1}`) || [], ...axisStyle() },
    yAxis: { type: 'value', name: '出现率', ...axisStyle() },
    series,
  }), true
}

function renderSum() {
  if (!sumChartRef.value || !spanChartRef.value || !sumdist.value) return
  const t = getTheme()
  if (!sumChart) sumChart = echarts.init(sumChartRef.value)
  if (!spanChart) spanChart = echarts.init(spanChartRef.value)
  const sd = sumdist.value.sum_dist
  const pd = sumdist.value.span_dist
  sumChart.setOption({
    title: { text: '和值分布', left: 'center', textStyle: { fontSize: 14 } },
    tooltip: { trigger: 'axis', ...tooltipStyle(isDark.value) },
    grid: { left: 50, right: 20, top: 40, bottom: 40 },
    xAxis: { type: 'category', data: sd.map((x) => x.label), axisLabel: { rotate: 30, color: t.textColor } },
    yAxis: { type: 'value', name: '期数', ...axisStyle() },
    series: [{
      type: 'bar',
      data: sd.map((x) => x.count),
      itemStyle: { color: PALETTE.amber },
      markLine: sumdist.value.sum_theoret ? theoryLine(sumdist.value.sum_theoret) : undefined,
    }],
  }), true
  spanChart.setOption({
    title: { text: '跨度分布', left: 'center', textStyle: { fontSize: 14 } },
    tooltip: { trigger: 'axis', ...tooltipStyle(isDark.value) },
    grid: { left: 50, right: 20, top: 40, bottom: 40 },
    xAxis: { type: 'category', data: pd.map((x) => x.label), axisLabel: { rotate: 30, color: t.textColor } },
    yAxis: { type: 'value', name: '期数', ...axisStyle() },
    series: [{
      type: 'bar',
      data: pd.map((x) => x.count),
      itemStyle: { color: PALETTE.green },
      markLine: theorySpanMean.value ? theoryLine(theorySpanMean.value) : undefined,
    }],
  }), true
}

function render() {
  renderDev()
  renderRoll()
  renderSum()
}

function onResize() {
  devChart?.resize()
  rollChart?.resize()
  sumChart?.resize()
  spanChart?.resize()
}

onMounted(async () => {
  await lotteryStore.load()
  load()
  window.addEventListener('resize', onResize)
})
watch([code, () => lotteryStore.position], () => load())
onBeforeUnmount(() => {
  window.removeEventListener('resize', onResize)
  devChart?.dispose()
  rollChart?.dispose()
  sumChart?.dispose()
  spanChart?.dispose()
})
</script>

<style scoped>
.card-header { display: flex; justify-content: space-between; align-items: center; }
.stat-box {
  text-align: center;
  padding: 12px;
  background: var(--color-surface-2);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-md);
}
.stat-label { font-size: var(--fs-sm); color: var(--color-muted); margin-bottom: 4px; }
.stat-value { font-size: 20px; font-weight: 600; font-variant-numeric: tabular-nums; }
.hint { margin-top: 8px; font-size: var(--fs-sm); color: var(--color-muted); }
</style>