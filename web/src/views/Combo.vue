<template>
  <div class="page-enter">
    <PageHeader title="组合分析" subtitle="连号 / 重号 / 跨度分布与占比" />
    <el-card>
      <ChartGuide
        lead="三张图分别看「连号、与上期重复的号、最大号与最小号之差」在历史中出现过多少期。柱越高表示这种组合形态越常见。"
        :items="[
          { term: '连号', desc: '主号码排序后，相邻差 1 的连续段数。如 03,04,05,12 记为 1 组连号；03,04,12,13 记为 2 组连号。', swatch: { shape: 'bar', tone: 'warm' } },
          { term: '重号', desc: '本期与上一期重复的主号码个数，如「1重号」表示沿用上期 1 个号。', swatch: { shape: 'bar', tone: 'green' } },
          { term: '跨度', desc: '本期最大号减最小号，按每 10 个号分桶（如「跨度 20-29」）。', swatch: { shape: 'bar', tone: 'accent' } },
        ]"
        note="这些是已开奖号码的形态描述，用来了解常见组合范围；位选型（福彩3D / 排列3）按三位数字合并统计。"
      />
      <el-row :gutter="16">
        <el-col :span="8">
          <div ref="consecChartRef" style="height: 320px"></div>
        </el-col>
        <el-col :span="8">
          <div ref="repeatChartRef" style="height: 320px"></div>
        </el-col>
        <el-col :span="8">
          <div ref="spanChartRef" style="height: 320px"></div>
        </el-col>
      </el-row>
      <el-descriptions :column="1" border style="margin-top: 16px">
        <el-descriptions-item label="参与统计期数">{{ result?.total_draws }}</el-descriptions-item>
        <el-descriptions-item label="连号分布">
          <el-tag v-for="c in result?.consecutive || []" :key="c.label" size="small" style="margin-right: 8px">
            {{ c.label }}: {{ c.count }} 期 ({{ (c.ratio * 100).toFixed(1) }}%)
          </el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="重号分布">
          <el-tag v-for="r in result?.repeat || []" :key="r.label" size="small" style="margin-right: 8px">
            {{ r.label }}: {{ r.count }} 期 ({{ (r.ratio * 100).toFixed(1) }}%)
          </el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="跨度分布">
          <el-tag v-for="s in result?.span || []" :key="s.label" size="small" style="margin-right: 8px">
            {{ s.label }}: {{ s.count }} 期 ({{ (s.ratio * 100).toFixed(1) }}%)
          </el-tag>
        </el-descriptions-item>
      </el-descriptions>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import {ref, watch, onMounted, onBeforeUnmount, nextTick, computed} from 'vue'
import * as echarts from 'echarts'
import { api } from '@/api'
import { useLotteryStore } from '@/stores/lottery'
import { useStatsCacheStore } from '@/stores/statsCache'
import { useChartTheme, tooltipStyle } from '@/composables/useChartTheme'
import PageHeader from '@/components/PageHeader.vue'
import { PALETTE } from '@/utils/chartPalette'
import ChartGuide from '@/components/ChartGuide.vue'

interface ComboItem { label: string; count: number; ratio: number }
interface ComboResult {
  lottery_code: string
  total_draws: number
  consecutive: ComboItem[]
  repeat: ComboItem[]
  span: ComboItem[]
}

const lotteryStore = useLotteryStore()
const statsCache = useStatsCacheStore()
const { getTheme, isDark } = useChartTheme()
const code = computed(() => lotteryStore.currentCode)
const result = ref<ComboResult | null>(null)
const consecChartRef = ref<HTMLElement>()
const repeatChartRef = ref<HTMLElement>()
const spanChartRef = ref<HTMLElement>()
let consecChart: echarts.ECharts | null = null
let repeatChart: echarts.ECharts | null = null
let spanChart: echarts.ECharts | null = null

async function load() {
  result.value = await statsCache.fetch<ComboResult>('combo', { lottery_code: code.value }, api.combo)
  await nextTick()
  render()
}

function renderBarChart(dom: HTMLElement | undefined, data: ComboItem[], title: string, color: string, setter: (c: echarts.ECharts) => void, getter: () => echarts.ECharts | null) {
  if (!dom || !data.length) return
  let chart = getter()
  if (!chart) {
    chart = echarts.init(dom)
    setter(chart)
  }
  chart.setOption({
    title: { text: title, left: 'center', textStyle: { fontSize: 14, color: getTheme().textColor } },
    tooltip: { trigger: 'axis', ...tooltipStyle(isDark.value) },
    grid: { left: 50, right: 20, top: 40, bottom: 40 },
    xAxis: { type: 'category', data: data.map((x) => x.label), axisLabel: { rotate: 30, color: getTheme().textColor } },
    yAxis: { type: 'value', name: '期数', nameTextStyle: { color: getTheme().textColor }, axisLabel: { color: getTheme().textColor }, splitLine: { lineStyle: { color: getTheme().splitLineColor } } },
    series: [{ type: 'bar', data: data.map((x) => x.count), itemStyle: { color } }],
  }), true
}

function render() {
  if (!result.value) return
  renderBarChart(consecChartRef.value, result.value.consecutive, '连号分布', PALETTE.amber, (c) => { consecChart = c }, () => consecChart)
  renderBarChart(repeatChartRef.value, result.value.repeat, '重号分布', PALETTE.green, (c) => { repeatChart = c }, () => repeatChart)
  renderBarChart(spanChartRef.value, result.value.span, '跨度分布', PALETTE.amberLight, (c) => { spanChart = c }, () => spanChart)
}

function onResize() { consecChart?.resize(); repeatChart?.resize(); spanChart?.resize() }
onMounted(async () => {
  await lotteryStore.load()
  load()
  window.addEventListener('resize', onResize)
})
watch(code, () => load())
onBeforeUnmount(() => {
  window.removeEventListener('resize', onResize)
  consecChart?.dispose()
  repeatChart?.dispose()
  spanChart?.dispose()
})
</script>

<style scoped>
/* 页内无局部样式 */
</style>