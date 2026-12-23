<template>
  <div class="page-enter">
    <PageHeader title="蒙特卡洛模拟" subtitle="均匀随机选号的基线表现，用于对照任何策略">
      <template #actions>
        <el-select v-model="sims" size="small" style="width: 120px" @change="load">
          <el-option label="1000 次" :value="1000" />
          <el-option label="5000 次" :value="5000" />
          <el-option label="10000 次" :value="10000" />
        </el-select>
        <el-button size="small" @click="load">模拟</el-button>
      </template>
    </PageHeader>
    <el-card>
      <div v-loading="loading">
        <el-alert v-if="result" :closable="false" type="success" style="margin-bottom: 12px">
          <template #title>
            均匀随机模拟基线：每期随机选 {{ sims }} 注，模拟 {{ result.per_draw }} 期 · 理论期望 {{ result.theoret.toFixed(2) }} 个/期
          </template>
        </el-alert>
        <el-row :gutter="12" style="margin-bottom: 12px">
          <el-col :span="8">
            <el-statistic title="平均每期命中" :value="result?.summary?.avg_hit ?? 0" :precision="2" />
          </el-col>
          <el-col :span="8">
            <el-statistic title="最高命中" :value="result?.summary?.max_hit ?? 0" />
          </el-col>
          <el-col :span="8">
            <el-statistic title="模拟次数" :value="result?.sims ?? 0" />
          </el-col>
        </el-row>
        <ChartGuide
          lead="横轴是「一期中了几个号」，纵轴是这种命中数在模拟中出现了多少次。柱形越高，说明这种结果越常见。"
          :items="[
            { term: '模拟基线', desc: `每期纯随机选号，重复 ${result?.sims ?? '-'} 次，用来回答「什么都不分析时，正常能中几个」。`, swatch: { shape: 'bar', tone: 'green' } },
            { term: '理论期望', desc: '完全由中奖概率算出的平均命中数；模拟柱形的重心应落在这里附近。' },
          ]"
          note="任何选号策略只有长期显著优于这条基线，才说明有统计意义；彩票开奖彼此独立，本工具不提供预测。"
        />
        <div ref="chartRef" style="height: 320px"></div>
        <el-alert type="info" :closable="false" style="margin-top: 12px">
          说明：模拟用于验证「随机选号」的基线表现。任何选号策略若长期显著优于该基线，才说明有统计意义（彩票开奖是独立随机事件，本工具不提供预测）。
        </el-alert>
      </div>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import {ref, watch, onMounted, onBeforeUnmount, nextTick, computed} from 'vue'
import * as echarts from 'echarts'
import { api, type SimulateResult } from '@/api'
import { useLotteryStore } from '@/stores/lottery'
import { useChartTheme, tooltipStyle } from '@/composables/useChartTheme'
import PageHeader from '@/components/PageHeader.vue'
import ChartGuide from '@/components/ChartGuide.vue'
import { PALETTE } from '@/utils/chartPalette'

const lotteryStore = useLotteryStore()
const { getTheme, isDark } = useChartTheme()
const code = computed(() => lotteryStore.currentCode)
const sims = ref(5000)
const result = ref<SimulateResult | null>(null)
const loading = ref(false)
const chartRef = ref<HTMLElement>()
let chart: echarts.ECharts | null = null

async function load() {
  loading.value = true
  try {
    result.value = await api.simulate({ lottery_code: code.value, sims: sims.value })
    await nextTick()
    renderChart()
  } finally {
    loading.value = false
  }
}

function renderChart() {
  if (!chartRef.value || !result.value) return
  if (!chart) chart = echarts.init(chartRef.value)
  const theme = getTheme()
  chart.setOption({
    title: { text: '命中个数分布（模拟）', left: 'center', textStyle: { fontSize: 14, color: theme.textColor } },
    tooltip: { trigger: 'axis', ...tooltipStyle(isDark.value) },
    grid: { left: 50, right: 20, top: 40, bottom: 40 },
    xAxis: { type: 'category', data: result.value.dist.map((d) => d.label), axisLabel: { color: theme.textColor } },
    yAxis: { type: 'value', name: '次数', nameTextStyle: { color: theme.textColor }, axisLabel: { color: theme.textColor }, splitLine: { lineStyle: { color: theme.splitLineColor } } },
    series: [{ type: 'bar', data: result.value.dist.map((d) => d.count), itemStyle: { color: PALETTE.green } }],
  }), true
}

function onResize() { chart?.resize() }
onMounted(async () => {
  await lotteryStore.load()
  load()
  window.addEventListener('resize', onResize)
})
watch(code, () => load())
onBeforeUnmount(() => {
  window.removeEventListener('resize', onResize)
  chart?.dispose()
})
</script>

<style scoped>
/* 页内无局部样式 */
</style>