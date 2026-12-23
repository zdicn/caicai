<template>
  <div class="page-enter">
    <PageHeader title="历史回测" subtitle="选号策略在验证期内的命中表现 vs 理论期望">
      <template #actions>
        <el-select v-model="strategy" size="small" style="width: 120px" @change="load">
          <el-option label="热号策略" value="hot" />
          <el-option label="冷号策略" value="cold" />
          <el-option label="均衡策略" value="balance" />
          <el-option label="随机策略" value="random" />
        </el-select>
        <el-button size="small" @click="load">回测</el-button>
      </template>
    </PageHeader>
    <el-card>
      <div v-loading="loading">
        <el-alert v-if="result" :closable="false" type="info" style="margin-bottom: 12px">
          <template #title>
            {{ strategyLabel }}策略 · {{ result.train_periods }} 期训练 / {{ result.test_periods }} 期验证 · 理论期望 {{ result.theoret.toFixed(2) }} 个/期
          </template>
        </el-alert>
        <el-row :gutter="12" style="margin-bottom: 12px">
          <el-col :span="6">
            <el-statistic title="平均每期命中" :value="result?.summary?.avg_hit ?? 0" :precision="2" />
          </el-col>
          <el-col :span="6">
            <el-statistic title="单期最高命中" :value="result?.summary?.max_hit ?? 0" />
          </el-col>
          <el-col :span="6">
            <el-statistic title="全中次数" :value="result?.summary?.full_count ?? 0" />
          </el-col>
          <el-col :span="6">
            <el-statistic title="验证期数" :value="result?.test_periods ?? 0" />
          </el-col>
        </el-row>
        <ChartGuide
          lead="横轴是「一期中了几个号」，纵轴是有多少期命中了这个数。若分布明显偏向理论期望右侧才值得进一步核查。"
          :items="[
            { term: '训练 / 验证', desc: '前 80% 的历史期用来选号（训练期），后 20% 才拿来检验（验证期），避免「事后挑最优」。' },
            { term: '理论期望', desc: '纯随机选号平均每期能中的个数；例如双色球红球约 6×6/33≈1.09 个。' },
            { term: '四种策略', desc: '热号＝取训练期最常出；冷号＝取最少出；均衡＝按理论配比；随机＝无规则抽取。' },
          ]"
          note="验证期命中数围绕理论期望上下波动属正常；换策略反复试直到「好看」会制造伪信号。"
        />
        <div ref="chartRef" style="height: 320px"></div>
        <el-table :data="result?.per_period || []" stripe style="margin-top: 12px" max-height="400">
          <el-table-column prop="issue" label="期号" width="110" />
          <el-table-column prop="date" label="日期" width="110" />
          <el-table-column prop="hit" label="命中数" width="90">
            <template #default="{ row }">
              <el-tag :type="row.hit >= 3 ? 'success' : row.hit >= 2 ? 'warning' : 'info'" size="small">{{ row.hit }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="选号" min-width="200">
            <template #default="{ row }">
              <span v-for="(n, i) in row.tick" :key="i" style="margin-right: 4px">{{ pad(n) }}</span>
            </template>
          </el-table-column>
        </el-table>
      </div>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted, onBeforeUnmount, nextTick } from 'vue'
import * as echarts from 'echarts'
import { api, type BacktestResult } from '@/api'
import { useLotteryStore } from '@/stores/lottery'
import { useChartTheme, tooltipStyle } from '@/composables/useChartTheme'
import PageHeader from '@/components/PageHeader.vue'
import ChartGuide from '@/components/ChartGuide.vue'
import { PALETTE } from '@/utils/chartPalette'

const lotteryStore = useLotteryStore()
const { getTheme, isDark } = useChartTheme()
const code = computed(() => lotteryStore.currentCode)
const strategy = ref('hot')
const result = ref<BacktestResult | null>(null)
const loading = ref(false)
const chartRef = ref<HTMLElement>()
let chart: echarts.ECharts | null = null

const strategyLabel = computed(() =>
  strategy.value === 'hot' ? '热号' : strategy.value === 'cold' ? '冷号' : strategy.value === 'balance' ? '均衡' : '随机'
)
function pad(n: number) { return String(n).padStart(2, '0') }

async function load() {
  loading.value = true
  try {
    result.value = await api.backtest({ lottery_code: code.value, strategy: strategy.value })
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
    title: { text: '命中个数分布', left: 'center', textStyle: { fontSize: 14, color: theme.textColor } },
    tooltip: { trigger: 'axis', ...tooltipStyle(isDark.value) },
    grid: { left: 50, right: 20, top: 40, bottom: 40 },
    xAxis: { type: 'category', data: result.value.dist.map((d) => d.label), axisLabel: { color: theme.textColor } },
    yAxis: { type: 'value', name: '期数', nameTextStyle: { color: theme.textColor }, axisLabel: { color: theme.textColor }, splitLine: { lineStyle: { color: theme.splitLineColor } } },
    series: [{ type: 'bar', data: result.value.dist.map((d) => d.count), itemStyle: { color: PALETTE.amber } }],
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