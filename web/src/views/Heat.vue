<template>
  <div class="page-enter">
    <PageHeader title="冷热分布" :subtitle="`${lotteryStore.currentPositionName} · 按频率分档统计冷热号数量与观测频率`" />
    <el-card>
      <el-row :gutter="16">
        <el-col :span="8">
          <el-statistic title="热号数量" :value="counts.hot" />
        </el-col>
        <el-col :span="8">
          <el-statistic title="温号数量" :value="counts.warm" />
        </el-col>
        <el-col :span="8">
          <el-statistic title="冷号数量" :value="counts.cold" />
        </el-col>
      </el-row>
      <ChartGuide
        :lead="`当前统计「${lotteryStore.currentPositionName}」：把每个号码按「实际出现频率」与理论频率的比值分成热、温、冷三档，柱越高表示近期出现越多。`"
        :items="[
          { term: '红 / 琥珀 / 灰', desc: '热 / 温 / 冷：频率高于理论值 1.2 倍判热，低于 0.8 倍判冷，中间为温。', swatch: { shape: 'bar', tone: 'hot' } },
          { term: '理论频率线', desc: `均匀随机下每号应占约 ${(theoryFreq * 100).toFixed(1)}%，虚线即这条基准。`, swatch: { shape: 'dash', tone: 'text' } },
          { term: '频率', desc: '该号出现次数占统计区间总期数的比例（按每期开出个数归一）。' },
        ]"
        note="分档基于观察数据，不是预测。热号转冷、冷号转热都属正常波动；请结合顶部「统计区间」一起看。"
      />
      <div ref="chartRef" style="height: 320px; margin-top: 16px"></div>
      <el-divider />
      <el-table :data="result?.balls || []" v-loading="loading" stripe>
        <el-table-column label="号码" width="80">
          <template #default="{ row }">
            <BallNumber :value="row.number" variant="soft" :tone="row.heat_level === 'hot' ? 'red' : row.heat_level === 'cold' ? 'blue' : 'amber'" :pad="true" size="sm" />
          </template>
        </el-table-column>
        <el-table-column label="频率" width="110">
          <template #default="{ row }">{{ (row.frequency * 100).toFixed(2) }}%</template>
        </el-table-column>
        <el-table-column prop="count" label="出现次数" width="90" />
        <el-table-column label="状态">
          <template #default="{ row }">
            <el-tag :type="heatType(row.heat_level)" size="small">{{ heatLabel(row.heat_level) }}</el-tag>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted, onBeforeUnmount, nextTick } from 'vue'
import * as echarts from 'echarts'
import { api, type StatsResult } from '@/api'
import { useLotteryStore } from '@/stores/lottery'
import { useStatsCacheStore } from '@/stores/statsCache'
import { useChartTheme, tooltipStyle } from '@/composables/useChartTheme'
import PageHeader from '@/components/PageHeader.vue'
import BallNumber from '@/components/BallNumber.vue'
import ChartGuide from '@/components/ChartGuide.vue'
import { heatColor } from '@/utils/chartPalette'

const lotteryStore = useLotteryStore()
const statsCache = useStatsCacheStore()
const { getTheme, isDark } = useChartTheme()
const code = computed(() => lotteryStore.currentCode)
const theoryFreq = computed(() => {
  const s = lotteryStore.current?.balls?.[lotteryStore.position]
  return s ? s.count / (s.max - s.min + 1) : 0
})
const result = ref<StatsResult | null>(null)
const loading = ref(false)
const chartRef = ref<HTMLElement>()
let chart: echarts.ECharts | null = null

const counts = computed(() => {
  const c = { hot: 0, warm: 0, cold: 0 }
  for (const b of result.value?.balls || []) {
    if (b.heat_level === 'hot') c.hot++
    else if (b.heat_level === 'cold') c.cold++
    else c.warm++
  }
  return c
})

function heatType(level: string) {
  return level === 'hot' ? 'danger' : level === 'cold' ? 'info' : 'warning'
}
function heatLabel(level: string) {
  return level === 'hot' ? '热' : level === 'cold' ? '冷' : '温'
}

async function load() {
  loading.value = true
  try {
    result.value = await statsCache.fetch<StatsResult>('heat', { lottery_code: code.value, position: lotteryStore.position }, api.heat)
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
    xAxis: { type: 'category', data: balls.map((b) => b.number), axisLabel: { color: theme.textColor }, axisLine: { lineStyle: { color: theme.axisLineColor } } },
    yAxis: { type: 'value', name: '频率', nameTextStyle: { color: theme.textColor }, axisLabel: { color: theme.textColor }, axisLine: { lineStyle: { color: theme.axisLineColor } }, splitLine: { lineStyle: { color: theme.splitLineColor } } },
    series: [
      {
        type: 'bar',
        data: balls.map((b) => ({
          value: +(b.frequency * 100).toFixed(2),
          itemStyle: { color: heatColor(b.heat_level) },
        })),
        markLine: theoryFreq.value > 0 ? {
          silent: true,
          symbol: 'none',
          lineStyle: { color: theme.textColor, type: 'dashed', width: 1, opacity: 0.55 },
          label: { show: true, position: 'insideEndTop', formatter: `理论 ${(theoryFreq.value * 100).toFixed(1)}%`, color: theme.textColor, fontSize: 11 },
          data: [{ yAxis: +(theoryFreq.value * 100).toFixed(2) }],
        } : undefined,
      },
    ],
  }), true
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
/* 页内无局部样式 */
</style>