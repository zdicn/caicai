<template>
  <div class="page-enter">
    <PageHeader
      title="随机性与漂移体检"
      subtitle="六项可证伪检验：均匀性 / 形态 / 独立性 / 联合依赖 / 变点 / 样本外预测力"
    />

    <el-card style="margin-bottom: 16px">
      <div class="audit-summary">
        <div class="stat-box">
          <div class="stat-label">当前区间</div>
          <div class="stat-value stat-value--text">{{ windowStore.current.label }}</div>
          <div class="stat-sub">{{ result ? `${result.from} ~ ${result.to}` : '-' }}</div>
        </div>
        <div class="stat-box">
          <div class="stat-label">样本量</div>
          <div class="stat-value">{{ result?.total_draws ?? '-' }}</div>
          <div class="stat-sub">期</div>
        </div>
        <div class="stat-box">
          <div class="stat-label">最小可检出偏差</div>
          <div class="stat-value">{{ minDevText }}</div>
          <div class="stat-sub">Bonferroni z=3，相对均匀期望</div>
        </div>
        <div class="stat-box">
          <div class="stat-label">有效统计起点</div>
          <div class="stat-value stat-value--text">{{ result?.effective_from || '全量可用' }}</div>
          <div class="stat-sub">结构断点之后</div>
        </div>
      </div>
      <el-alert
        v-if="result"
        :title="result.conclusion"
        :type="hasSig ? 'warning' : 'success'"
        :closable="false"
        style="margin-top: 14px"
      />
    </el-card>

    <el-card style="margin-bottom: 16px">
      <template #header><span>六项检验明细（BH 多重校正）</span></template>
      <ChartGuide
        lead="六项检验分别从六个角度问同一个问题：「这批开奖数据还能用纯随机解释吗？」没有图表，读表只需看「校正 p」和「判定」两列。"
        :items="[
          { term: 'p 值', desc: '假设完全均匀随机，出现当前这种偏差的概率。越小越可疑，低于 0.05 才算候选信号。' },
          { term: '校正 p / BH', desc: '同时做 6 项检验会碰巧出现小 p 值，BH 校正把门槛收紧，以「校正 p」为准。' },
          { term: '最小可检出偏差', desc: '当前样本量下，统计方法有多大把握检出多强的偏差；数值越大说明样本越少、越容易漏检。' },
          { term: '六项含义', desc: '均匀性＝各号出现是否等频；形态＝和值/跨度/奇偶等是否合理论；独立性＝上期能否影响下期；联合依赖＝号码两两是否绑在一起；变点＝中途规则是否变过；样本外预测力＝前段规律能否在后段复现。' },
        ]"
        note="「正常」= 没有足够证据拒绝随机，不等于证明随机；「显著」也可能是多重比较或随机波动，需看能否跨区间复现。"
      />
      <el-table :data="result?.checks || []" size="small" v-loading="loading">
        <el-table-column prop="name" label="检验项" width="200" />
        <el-table-column label="统计量" width="110">
          <template #default="{ row }">{{ row.statistic.toFixed(3) }}</template>
        </el-table-column>
        <el-table-column label="原始 p" width="100">
          <template #default="{ row }">{{ row.p_value.toFixed(4) }}</template>
        </el-table-column>
        <el-table-column label="校正 p" width="100">
          <template #default="{ row }">
            <span :class="row.significant ? 'is-sig' : ''">{{ row.adjusted_p.toFixed(4) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="判定" width="90">
          <template #default="{ row }">
            <el-tag size="small" :type="row.significant ? 'warning' : 'success'" effect="plain">
              {{ row.significant ? '显著' : '正常' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="detail" label="依据" />
      </el-table>
      <div class="hint">
        所有检验均在「顶部区间」选定的样本上执行；形状均值用精确组合理论而非经验均值，变点与对共现用蒙特卡洛校正扫描极值。
        单项 p&lt;0.05 在 6 项检验下并不稀奇，以 BH 校正后判定为准。
      </div>
    </el-card>

    <el-card>
      <template #header><span>区间选择依据（实测）</span></template>
      <el-table :data="GUIDE" size="small">
        <el-table-column prop="window" label="区间" width="120" />
        <el-table-column prop="power" label="可检出最小相对偏差" width="180" />
        <el-table-column prop="use" label="适用定位" />
      </el-table>
      <div class="hint">
        大乐透 2007–2013 前区和值均值 97.38（理论 90，+10.9σ），2014 起为 88.73（−1.8σ）并全面通过均匀/共现检验，
        故「有效区间」为大乐透默认口径（2014-01-01 起），其余彩种全量可用。当年样本通常仅约 150~350 期（随开奖进度变化），
        只能检出较强偏差，适合观察近期漂移，不适合作为统计基线。不同窗口的样本外命中 z 值无稳定复现，
        故不提供「自动寻找最佳窗口」，以免挑出伪信号。
      </div>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api, type AuditResult } from '@/api'
import { useLotteryStore } from '@/stores/lottery'
import { useStatsWindowStore } from '@/stores/statsWindow'
import PageHeader from '@/components/PageHeader.vue'
import ChartGuide from '@/components/ChartGuide.vue'

const lotteryStore = useLotteryStore()
const windowStore = useStatsWindowStore()
const result = ref<AuditResult | null>(null)
const loading = ref(false)
const hasSig = computed(() => result.value?.checks.some((c) => c.significant) ?? false)
const minDevText = computed(() =>
  result.value ? `≥ ${(result.value.min_detectable_deviation * 100).toFixed(0)}%` : '-'
)

const GUIDE = [
  { window: '有效区间（默认）', power: '7% ~ 20%', use: '统计基线、理论分布、组号约束；已剔除大乐透早期断点' },
  { window: '当年', power: '28% ~ 59%', use: '近期观察，需配合噪声带，勿据此判定热冷号' },
  { window: '近 200 / 500 期', power: '23% ~ 52%', use: '中短期漂移比对，功效有限' },
  { window: '全部历史', power: '7% ~ 20%', use: '大乐透含 2007–2013 非平稳档案，仅用于断点核对' },
]

async function load() {
  if (!lotteryStore.currentCode) return
  loading.value = true
  result.value = null
  try {
    result.value = await api.audit({ lottery_code: lotteryStore.currentCode })
  } finally {
    loading.value = false
  }
}

watch(() => lotteryStore.currentCode, load, { immediate: true })
</script>

<style scoped>
.audit-summary { display: grid; grid-template-columns: repeat(4, 1fr); gap: 12px; }
.stat-value--text { font-size: 18px; }
.stat-sub { font-size: 12px; color: var(--color-muted); margin-top: 4px; }
.is-sig { color: var(--color-accent, #d97b06); font-weight: 600; }
.hint { font-size: 12px; color: var(--color-muted); line-height: 1.7; margin-top: 12px; }
@media (max-width: 900px) { .audit-summary { grid-template-columns: repeat(2, 1fr); } }
</style>
