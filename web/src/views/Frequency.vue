<template>
  <div class="page-enter">
    <PageHeader
      title="频率统计"
      :subtitle="`${lotteryStore.currentPositionName} · 各号码出现次数与频率分布，冷热分档对照`"
      :show-lottery="true"
    >
      <template #actions>
        <el-select v-model="exportFormat" size="small" style="width: 90px">
          <el-option label="CSV" value="csv" />
          <el-option label="Excel" value="xlsx" />
        </el-select>
        <el-button size="small" @click="exportCSV">导出</el-button>
      </template>
    </PageHeader>
    <el-card>
      <ChartGuide
        :lead="`当前统计「${lotteryStore.currentPositionName}」：每个号码在统计区间内出现了多少次。柱越高表示出现越频繁；虚线是「完全均匀随机」时每个号码应有的平均次数。`"
        :items="[
          { term: '红 / 琥珀 / 灰', desc: '热 / 温 / 冷。以理论频率为基准：高于理论 1.2 倍判热，低于 0.8 倍判冷，其余为温。', swatch: { shape: 'bar', tone: 'hot' } },
          { term: '理论频率', desc: `当前彩种每号理论出现率约 ${(theoryFreq * 100).toFixed(1)}%，虚线对应期望 ${expectedCount.toFixed(1)} 次。`, swatch: { shape: 'dash', tone: 'text' } },
          { term: '当前 / 最大遗漏', desc: '当前遗漏＝距上次开出过了几期；最大遗漏＝本区间内最长的一段未出期数。' },
        ]"
        note="冷热与遗漏只描述已发生的统计结果。每期开奖相互独立，冷号不会因为「久未出现」而提高下期概率。"
      />
      <div ref="chartRef" style="height: 360px"></div>
      <el-table :data="result?.balls || []" v-loading="loading" stripe style="margin-top: 12px">
        <el-table-column label="号码" width="80">
          <template #default="{ row }">
            <BallNumber :value="row.number" variant="soft" :tone="row.heat_level === 'hot' ? 'red' : row.heat_level === 'cold' ? 'neutral' : 'amber'" :pad="true" size="sm" />
          </template>
        </el-table-column>
        <el-table-column prop="count" label="出现次数" width="90" sortable />
        <el-table-column label="频率" width="170">
          <template #default="{ row }">
            <div style="display: flex; align-items: center; gap: 8px">
              <span class="mono">{{ (row.frequency * 100).toFixed(2) }}%</span>
              <div class="freq-bar">
                <div class="freq-bar__fill" :class="row.heat_level" :style="{ width: freqPct(row) }" />
              </div>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="current_omit" label="当前遗漏" width="90" />
        <el-table-column prop="max_omit" label="最大遗漏" width="90" />
        <el-table-column label="冷热" width="80">
          <template #default="{ row }">
            <el-tag :type="heatType(row.heat_level)" size="small">{{ heatLabel(row.heat_level) }}</el-tag>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import {ref, watch, onMounted, onBeforeUnmount, nextTick, computed} from 'vue'
import * as echarts from 'echarts'
import { api, type StatsResult } from '@/api'
import { useLotteryStore } from '@/stores/lottery'
import { useStatsCacheStore } from '@/stores/statsCache'
import { useChartTheme, tooltipStyle } from '@/composables/useChartTheme'
import PageHeader from '@/components/PageHeader.vue'
import BallNumber from '@/components/BallNumber.vue'
import ChartGuide from '@/components/ChartGuide.vue'
import { PALETTE, heatColor } from '@/utils/chartPalette'

const lotteryStore = useLotteryStore()
const statsCache = useStatsCacheStore()
const { getTheme, isDark } = useChartTheme()
const code = computed(() => lotteryStore.currentCode)
const theoryFreq = computed(() => {
  const s = lotteryStore.current?.balls?.[lotteryStore.position]
  return s ? s.count / (s.max - s.min + 1) : 0
})
const expectedCount = computed(() => theoryFreq.value * (result.value?.total_draws || 0))
const exportFormat = ref('csv')
const result = ref<StatsResult | null>(null)
const loading = ref(false)
const chartRef = ref<HTMLElement>()
let chart: echarts.ECharts | null = null

function heatType(level: string) {
  return level === 'hot' ? 'danger' : level === 'cold' ? 'info' : 'warning'
}
function heatLabel(level: string) {
  return level === 'hot' ? '热' : level === 'cold' ? '冷' : '温'
}
/** 频率条宽度：以当前最大频率为满格基准 */
function freqPct(row: any) {
  const max = Math.max(...(result.value?.balls || []).map((b) => b.frequency), 1e-9)
  return `${Math.max(2, (row.frequency / max) * 100).toFixed(1)}%`
}

async function load() {
  loading.value = true
  try {
    result.value = await statsCache.fetch<StatsResult>('frequency', { lottery_code: code.value, position: lotteryStore.position }, api.frequency)
    await nextTick()
    renderChart()
  } finally {
    loading.value = false
  }
}

function renderChart() {
  if (!chartRef.value || !result.value) return
  if (!chart) chart = echarts.init(chartRef.value)
  const balls = result.value.balls
  const theme = getTheme()
  chart.setOption({
    tooltip: { trigger: 'axis', ...tooltipStyle(isDark.value) },
    grid: { left: 50, right: 20, top: 30, bottom: 40 },
    xAxis: {
      type: 'category',
      data: balls.map((b) => b.number),
      axisLabel: { color: theme.textColor },
      axisLine: { lineStyle: { color: theme.axisLineColor } },
    },
    yAxis: {
      type: 'value',
      name: '次数',
      nameTextStyle: { color: theme.textColor },
      axisLabel: { color: theme.textColor },
      axisLine: { lineStyle: { color: theme.axisLineColor } },
      splitLine: { lineStyle: { color: theme.splitLineColor } },
    },
    series: [
      {
        type: 'bar',
        data: balls.map((b) => ({
          value: b.count,
          itemStyle: { color: heatColor(b.heat_level) },
        })),
        markLine: expectedCount.value > 0 ? {
          silent: true,
          symbol: 'none',
          lineStyle: { color: theme.textColor, type: 'dashed', width: 1, opacity: 0.55 },
          label: { show: true, position: 'insideEndTop', formatter: `期望 ${expectedCount.value.toFixed(1)}`, color: theme.textColor, fontSize: 11 },
          data: [{ yAxis: +expectedCount.value.toFixed(1) }],
        } : undefined,
      },
    ],
  }), true
}

function exportCSV() {
  window.open(api.exportURL('stats/export', { lottery_code: code.value, position: lotteryStore.position, format: exportFormat.value }), '_blank')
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
.mono { font-variant-numeric: tabular-nums; }
</style>