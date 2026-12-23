<template>
  <div class="page-enter">
    <PageHeader title="遗漏分析" :subtitle="`${lotteryStore.currentPositionName} · 当前遗漏 vs 历史最大遗漏`" />
    <el-card>
      <ChartGuide
        :lead="`当前统计「${lotteryStore.currentPositionName}」：遗漏指某个号码已经连续多少期没有开出。红线是当前遗漏，灰线是历史最长遗漏；两条线越接近，说明该号快追平本区间最长纪录。`"
        :items="[
          { term: '当前遗漏', desc: '从最近一次开出到最新一期之间经过的期数；刚开出则为 0。', swatch: { shape: 'line', tone: 'hot' } },
          { term: '历史最大遗漏', desc: '当前统计区间内，该号曾连续未开出的最长纪录，作为参照上限。', swatch: { shape: 'line', tone: 'neutral' } },
          { term: '平均遗漏 / 遗漏比', desc: '平均遗漏＝两次开出之间的平均间隔；遗漏比＝当前遗漏 ÷ 最大遗漏，越接近 100% 越接近历史极值。' },
        ]"
        note="遗漏高不代表「该出了」。彩票每期独立抽取，历史遗漏不会改变下一期的中奖概率。"
      />
      <div ref="chartRef" style="height: 360px"></div>
      <el-table :data="result?.balls || []" v-loading="loading" stripe style="margin-top: 12px">
        <el-table-column label="号码" width="80">
          <template #default="{ row }">
            <BallNumber :value="row.number" variant="soft" tone="neutral" :pad="true" size="sm" />
          </template>
        </el-table-column>
        <el-table-column prop="count" label="出现次数" width="90" />
        <el-table-column prop="current_omit" label="当前遗漏" width="90" sortable />
        <el-table-column prop="max_omit" label="历史最大遗漏" width="120" />
        <el-table-column label="平均遗漏" width="90">
          <template #default="{ row }">{{ row.avg_omit.toFixed(1) }}</template>
        </el-table-column>
        <el-table-column label="遗漏比" width="100">
          <template #default="{ row }">
            <el-tag :type="ratioType(row)" size="small">{{ ratioText(row) }}</el-tag>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import {ref, watch, onMounted, onBeforeUnmount, nextTick, computed} from 'vue'
import * as echarts from 'echarts'
import { api, type StatsResult, type BallStat } from '@/api'
import { useLotteryStore } from '@/stores/lottery'
import { useStatsCacheStore } from '@/stores/statsCache'
import { useChartTheme, tooltipStyle } from '@/composables/useChartTheme'
import PageHeader from '@/components/PageHeader.vue'
import BallNumber from '@/components/BallNumber.vue'
import ChartGuide from '@/components/ChartGuide.vue'
import { PALETTE } from '@/utils/chartPalette'

const lotteryStore = useLotteryStore()
const statsCache = useStatsCacheStore()
const { getTheme, isDark } = useChartTheme()
const code = computed(() => lotteryStore.currentCode)
const result = ref<StatsResult | null>(null)
const loading = ref(false)
const chartRef = ref<HTMLElement>()
let chart: echarts.ECharts | null = null

function ratioText(row: BallStat) {
  if (row.max_omit === 0) return '-'
  return ((row.current_omit / row.max_omit) * 100).toFixed(0) + '%'
}
function ratioType(row: BallStat) {
  if (row.max_omit === 0) return 'info'
  const r = row.current_omit / row.max_omit
  if (r >= 0.8) return 'danger'
  if (r >= 0.5) return 'warning'
  return 'success'
}

async function load() {
  loading.value = true
  try {
    result.value = await statsCache.fetch<StatsResult>('omission', { lottery_code: code.value, position: lotteryStore.position }, api.omission)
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
    legend: { data: ['当前遗漏', '历史最大遗漏'], textStyle: { color: theme.textColor } },
    grid: { left: 50, right: 20, top: 40, bottom: 40 },
    xAxis: { type: 'category', data: balls.map((b) => b.number), axisLabel: { color: theme.textColor }, axisLine: { lineStyle: { color: theme.axisLineColor } } },
    yAxis: { type: 'value', name: '期数', nameTextStyle: { color: theme.textColor }, axisLabel: { color: theme.textColor }, axisLine: { lineStyle: { color: theme.axisLineColor } }, splitLine: { lineStyle: { color: theme.splitLineColor } } },
    series: [
      { name: '当前遗漏', type: 'line', data: balls.map((b) => b.current_omit), itemStyle: { color: PALETTE.red } },
      { name: '历史最大遗漏', type: 'line', data: balls.map((b) => b.max_omit), itemStyle: { color: PALETTE.neutral } },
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