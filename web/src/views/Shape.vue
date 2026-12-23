<template>
  <div class="page-enter">
    <PageHeader title="形态统计" subtitle="奇偶 / 大小分布与每期平均形态" />
    <el-card>
      <ChartGuide
        lead="两张柱状图分别统计「每期开出几个奇数」和「每期开出几个大号」出现了多少期。例如左图横轴 3 对应「3 奇 3 偶」这类期次。"
        :items="[
          { term: '奇数个数', desc: '主号码中奇数的数量；对应右列为该形态出现的期数。', swatch: { shape: 'bar', tone: 'warm' } },
          { term: '大号个数', desc: `大号定义为大于号码范围中点（${bigRange}）的号码；横轴表示每期大号个数。`, swatch: { shape: 'bar', tone: 'green' } },
          { term: '理论均值', desc: `均匀随机下，每期平均约 ${theoryOdd} 个奇数、${theoryBig} 个大号，可与下方实测均值对照。` },
        ]"
        note="形态分布接近中间高、两边低的钟形属正常；单期形态不构成下期提示。"
      />
      <el-row :gutter="16">
        <el-col :span="12">
          <div ref="oddChartRef" style="height: 320px"></div>
        </el-col>
        <el-col :span="12">
          <div ref="sizeChartRef" style="height: 320px"></div>
        </el-col>
      </el-row>
      <el-descriptions :column="2" border style="margin-top: 16px">
        <el-descriptions-item label="参与统计期数">{{ result?.total_draws }}</el-descriptions-item>
        <el-descriptions-item label="平均奇数个数">{{ result?.odd_avg.toFixed(2) }}</el-descriptions-item>
        <el-descriptions-item label="平均大号个数">{{ result?.big_avg.toFixed(2) }}</el-descriptions-item>
      </el-descriptions>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import {ref, watch, onMounted, onBeforeUnmount, nextTick, computed} from 'vue'
import * as echarts from 'echarts'
import { api, type ShapeResult } from '@/api'
import { useLotteryStore } from '@/stores/lottery'
import { useStatsCacheStore } from '@/stores/statsCache'
import { useChartTheme, tooltipStyle } from '@/composables/useChartTheme'
import PageHeader from '@/components/PageHeader.vue'
import { PALETTE } from '@/utils/chartPalette'
import ChartGuide from '@/components/ChartGuide.vue'

const lotteryStore = useLotteryStore()
const statsCache = useStatsCacheStore()
const { getTheme, isDark } = useChartTheme()
const code = computed(() => lotteryStore.currentCode)
const spec = computed(() => lotteryStore.current?.balls?.[0])
const bigRange = computed(() => {
  const s = spec.value
  if (!s) return '-'
  const mid = Math.floor((s.min + s.max) / 2)
  return `${mid + 1}~${s.max}`
})
const theoryOdd = computed(() => {
  const s = spec.value
  if (!s) return '-'
  const total = s.max - s.min + 1
  const odd = Math.ceil(total / 2)
  return (s.count * odd / total).toFixed(2)
})
const theoryBig = computed(() => {
  const s = spec.value
  if (!s) return '-'
  const total = s.max - s.min + 1
  const mid = Math.floor((s.min + s.max) / 2)
  return (s.count * (s.max - mid) / total).toFixed(2)
})
const result = ref<ShapeResult | null>(null)
const oddChartRef = ref<HTMLElement>()
const sizeChartRef = ref<HTMLElement>()
let oddChart: echarts.ECharts | null = null
let sizeChart: echarts.ECharts | null = null

async function load() {
  result.value = await statsCache.fetch<ShapeResult>('shape', { lottery_code: code.value }, api.shape)
  await nextTick()
  render()
}

function render() {
  if (!result.value) return
  if (oddChartRef.value) {
    if (!oddChart) oddChart = echarts.init(oddChartRef.value)
    const d = result.value.shape_dist
    const theme = getTheme()
    oddChart.setOption({
      title: { text: '奇偶分布', left: 'center', textStyle: { fontSize: 14, color: theme.textColor } },
      tooltip: { trigger: 'axis', ...tooltipStyle(isDark.value) },
      grid: { left: 50, right: 20, top: 40, bottom: 40 },
      xAxis: { type: 'category', data: d.map((x) => x.label), axisLabel: { color: theme.textColor } },
      yAxis: { type: 'value', name: '期数', nameTextStyle: { color: theme.textColor }, axisLabel: { color: theme.textColor }, splitLine: { lineStyle: { color: theme.splitLineColor } } },
      series: [{ type: 'bar', data: d.map((x) => x.count), itemStyle: { color: PALETTE.amber } }],
    }), true
  }
  if (sizeChartRef.value) {
    if (!sizeChart) sizeChart = echarts.init(sizeChartRef.value)
    const d = result.value.size_dist
    const theme = getTheme()
    sizeChart.setOption({
      title: { text: '大小分布', left: 'center', textStyle: { fontSize: 14, color: theme.textColor } },
      tooltip: { trigger: 'axis', ...tooltipStyle(isDark.value) },
      grid: { left: 50, right: 20, top: 40, bottom: 40 },
      xAxis: { type: 'category', data: d.map((x) => x.label), axisLabel: { color: theme.textColor } },
      yAxis: { type: 'value', name: '期数', nameTextStyle: { color: theme.textColor }, axisLabel: { color: theme.textColor }, splitLine: { lineStyle: { color: theme.splitLineColor } } },
      series: [{ type: 'bar', data: d.map((x) => x.count), itemStyle: { color: PALETTE.green } }],
    }), true
  }
}

function onResize() { oddChart?.resize(); sizeChart?.resize() }
onMounted(async () => {
  await lotteryStore.load()
  load()
  window.addEventListener('resize', onResize)
})
watch(code, () => load())
onBeforeUnmount(() => {
  window.removeEventListener('resize', onResize)
  oddChart?.dispose()
  sizeChart?.dispose()
})
</script>

<style scoped>
/* 页内无局部样式 */
</style>