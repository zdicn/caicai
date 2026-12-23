<template>
  <div class="page-enter">
    <PageHeader title="前瞻留样台账" subtitle="开奖前冻结组号与策略指纹，开奖后按原记录结算；杜绝事后挑方案" :show-lottery="false">
      <template #actions>
        <el-select v-model="scopeCode" size="small" style="width: 130px" @change="load">
          <el-option label="全部彩种" value="" />
          <el-option v-for="l in lotteryStore.lotteries" :key="l.code" :label="l.name" :value="l.code" />
        </el-select>
        <el-button size="small" type="primary" :loading="busy" @click="freeze">冻结下一期</el-button>
        <el-button size="small" :loading="busy" @click="settle">结算待核验</el-button>
        <el-button size="small" @click="load">刷新</el-button>
      </template>
    </PageHeader>

    <el-card style="margin-bottom: 16px" v-loading="loading">
      <div class="ledger-kpis">
        <div class="ledger-kpi">
          <div class="ledger-kpi__label">冻结 / 已结算</div>
          <div class="ledger-kpi__value">{{ sum.settled_count }}<small> / {{ sum.settled_count + sum.pending_count }}</small></div>
          <div class="ledger-kpi__sub">待开奖结算 {{ sum.pending_count }} 期</div>
        </div>
        <div class="ledger-kpi">
          <div class="ledger-kpi__label">期级中奖率 · 实测</div>
          <div class="ledger-kpi__value">{{ (sum.round_win_rate * 100).toFixed(1) }}<small>%</small></div>
          <div class="ledger-kpi__sub">精确理论期望 {{ sum.exact_expected_wins.toFixed(1) }} 期 · 泊松二项 p={{ sum.exact_theory_p.toFixed(4) }}</div>
        </div>
        <div class="ledger-kpi">
          <div class="ledger-kpi__label">中奖注数 / 总注数</div>
          <div class="ledger-kpi__value">{{ sum.win_tickets }}<small> / {{ sum.total_picks }}</small></div>
          <div class="ledger-kpi__sub">注级 {{ (sum.hit_rate * 100).toFixed(2) }}% · Wilson {{ fmtCI(sum.wilson_ci) }}</div>
        </div>
        <div class="ledger-kpi">
          <div class="ledger-kpi__label">累计投入 / 奖金</div>
          <div class="ledger-kpi__value">¥{{ sum.total_cost }}<small> / ¥{{ sum.total_payout.toFixed(0) }}</small></div>
          <div class="ledger-kpi__sub">实测回报率 {{ (sum.roi * 100).toFixed(1) }}%</div>
        </div>
      </div>
    </el-card>

    <el-card style="margin-bottom: 16px">
      <template #header><span>台账口径与意义</span></template>
      <ChartGuide
        lead="留样核验是按日期回溯复算，可反复重跑；前瞻台账则在每期开奖前把组号、策略参数指纹与数据截止期号写入本地数据库，开奖后按这份原始记录结算，形成真正无事后选择偏差的独立样本。"
        :items="[
          { term: '开奖前冻结', desc: '以「库中最新已开奖期号」为数据截止点，用与留样核验完全相同的确定性算法生成组号并落库。冻结时同步计算该组号结构在均匀开奖下的精确理论中奖概率。' },
          { term: '不可覆写', desc: '唯一键为（彩种 + 数据截止期号），重复点击「冻结下一期」只返回已有记录；策略参数变更不会修改任何已冻结方案，只影响下一次冻结。' },
          { term: '策略指纹', desc: '16 项策略参数规范化 JSON 的 FNV-1a 32 位摘要。汇总表按指纹统计已结算期数，可区分不同参数版本的长期表现。' },
          { term: '自动推进', desc: '每次自动抓取/更新完成后，系统先结算已开奖的冻结记录，再冻结当前最新一期之后的方案；也可手动触发结算与冻结。' },
          { term: '统计检验', desc: '以每条冻结记录的精确理论概率构造泊松二项精确双侧检验，直接对比实测中奖期数与完整零假设，避免单次随机基线噪声。小样本阶段仅作记录，不作预测结论。' },
        ]"
      />
      <div v-if="Object.keys(sum.config_fingerprints || {}).length" class="fingerprint-row">
        <span class="fingerprint-label">已结算策略指纹：</span>
        <el-tag v-for="(cnt, hash) in sum.config_fingerprints" :key="hash" size="small" effect="plain" style="margin-right: 8px">
          {{ hash }} · {{ cnt }} 期
        </el-tag>
      </div>
    </el-card>

    <el-card v-loading="loading">
      <template #header>
        <div class="card-header-inline">
          <span>逐期冻结与结算明细 · 点击行展开冻结组号</span>
          <el-text type="info" size="small">共 {{ entries.length }} 条</el-text>
        </div>
      </template>
      <el-table :data="entries" size="small" row-key="id" stripe>
        <el-table-column type="expand">
          <template #default="{ row }">
            <div class="picks-box">
              <div class="picks-title">冻结时组号（不可修改） · 策略指纹 {{ row.config_hash }}</div>
              <div v-for="(g, gi) in row.picks" :key="gi" class="picks-row">
                <span class="picks-idx">#{{ gi + 1 }}</span>
                <span v-for="(grp, pi) in g" :key="pi" class="picks-group">
                  <span v-for="n in grp" :key="n" class="ball-num">{{ pad(n) }}</span>
                  <span v-if="pi < g.length - 1" class="picks-sep">+</span>
                </span>
              </div>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="彩种" width="90">
          <template #default="{ row }">{{ nameOf(row.lottery_code) }}</template>
        </el-table-column>
        <el-table-column prop="cutoff_issue" label="数据截止期" width="115" />
        <el-table-column prop="target_issue" label="目标期" width="100" />
        <el-table-column prop="config_hash" label="策略指纹" width="100">
          <template #default="{ row }"><span class="mono">{{ row.config_hash }}</span></template>
        </el-table-column>
        <el-table-column prop="pick_count" label="注数" width="65" align="right" />
        <el-table-column label="精确理论概率" width="110" align="right">
          <template #default="{ row }">{{ (row.exact_win_prob * 100).toFixed(1) }}%</template>
        </el-table-column>
        <el-table-column label="状态" width="85" align="center">
          <template #default="{ row }">
            <el-tag :type="row.status === 'settled' ? 'success' : 'warning'" size="small" effect="plain">
              {{ row.status === 'settled' ? '已结算' : '待开奖' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="结算结果" min-width="140">
          <template #default="{ row }">
            <span v-if="row.status === 'settled'">
              <span :class="row.won ? 'win-yes' : 'win-no'">{{ row.won ? row.best_prize : '未中奖' }}</span>
              <span class="mono sub-text"> · ¥{{ row.payout.toFixed(0) }}</span>
            </span>
            <span v-else class="sub-text">—</span>
          </template>
        </el-table-column>
        <el-table-column prop="settled_issue" label="开奖期" width="100" />
        <el-table-column label="开奖号码" min-width="160">
          <template #default="{ row }"><span class="mono">{{ row.actual_numbers || '—' }}</span></template>
        </el-table-column>
        <el-table-column label="冻结时间" width="140">
          <template #default="{ row }">{{ fmtTime(row.created_at) }}</template>
        </el-table-column>
      </el-table>
      <el-empty v-if="!entries.length" description="暂无冻结记录；点击「冻结下一期」建立第一条前瞻留样" :image-size="72" />
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api, type LedgerEntry, type LedgerSummary } from '@/api'
import { useLotteryStore } from '@/stores/lottery'
import { useStrategyStore } from '@/stores/strategy'
import PageHeader from '@/components/PageHeader.vue'
import ChartGuide from '@/components/ChartGuide.vue'

const lotteryStore = useLotteryStore()
const strategyStore = useStrategyStore()
const scopeCode = ref('')
const loading = ref(false)
const busy = ref(false)
const entries = ref<LedgerEntry[]>([])
const sum = ref<LedgerSummary>({
  lottery_code: '', pending_count: 0, settled_count: 0, won_rounds: 0,
  round_win_rate: 0, wilson_ci: [0, 0], exact_expected_wins: 0, exact_theory_p: 0,
  total_picks: 0, win_tickets: 0, hit_rate: 0, total_cost: 0, total_payout: 0,
  roi: 0, config_fingerprints: {},
})

const emptyCI: [number, number] = [0, 0]
function fmtCI(ci: [number, number] | undefined) {
  const v = ci || emptyCI
  return `${(v[0] * 100).toFixed(0)}%~${(v[1] * 100).toFixed(0)}%`
}
function nameOf(code: string) { return lotteryStore.lotteries.find((l) => l.code === code)?.name || code }
function pad(n: number) { return String(n).padStart(2, '0') }
function fmtTime(s: string) { return s ? s.replace('T', ' ').slice(5, 16) : '—' }

async function load() {
  loading.value = true
  try {
    const [s, e] = await Promise.all([
      api.ledgerSummary(scopeCode.value || undefined),
      api.ledgerEntries(scopeCode.value || undefined, 150),
    ])
    sum.value = s
    entries.value = e
  } catch (e: any) {
    ElMessage.error(e?.message || '加载台账失败')
  } finally {
    loading.value = false
  }
}

async function freeze() {
  busy.value = true
  try {
    const res = await api.ledgerFreeze({
      ...(scopeCode.value ? { lottery_code: scopeCode.value } : {}),
      config: strategyStore.config,
    })
    ElMessage.success(`已冻结 ${res.frozen} 个彩种的下一期方案`)
    await load()
  } catch (e: any) {
    ElMessage.error(e?.message || '冻结失败')
  } finally {
    busy.value = false
  }
}

async function settle() {
  busy.value = true
  try {
    const res = await api.ledgerSettle(scopeCode.value || undefined)
    ElMessage.success(`已结算 ${res.settled} 期`)
    await load()
  } catch (e: any) {
    ElMessage.error(e?.message || '结算失败')
  } finally {
    busy.value = false
  }
}

onMounted(async () => {
  await lotteryStore.load()
  await load()
})
</script>

<style scoped>
.ledger-kpis { display: grid; grid-template-columns: repeat(4, 1fr); gap: 12px; }
.ledger-kpi { padding: 14px 16px; border: 1px solid var(--color-border); border-radius: var(--radius-sm); background: var(--color-surface); }
.ledger-kpi__label { font-size: var(--fs-xs); color: var(--color-muted); }
.ledger-kpi__value { margin-top: 6px; font-family: var(--font-mono); font-size: var(--fs-lg); font-weight: 700; color: var(--color-text); }
.ledger-kpi__value small { font-size: var(--fs-sm); font-weight: 500; color: var(--color-muted); }
.ledger-kpi__sub { margin-top: 4px; font-size: var(--fs-xs); color: var(--color-muted); }
.fingerprint-row { margin-top: 12px; padding-top: 10px; border-top: 1px dashed var(--color-border); }
.fingerprint-label { font-size: var(--fs-xs); color: var(--color-muted); margin-right: 6px; }
.picks-box { padding: 6px 12px; }
.picks-title { font-size: var(--fs-xs); color: var(--color-muted); margin-bottom: 8px; }
.picks-row { display: flex; align-items: center; gap: 10px; margin: 6px 0; }
.picks-idx { font-family: var(--font-mono); font-size: var(--fs-xs); color: var(--color-muted); width: 26px; }
.picks-group { display: inline-flex; align-items: center; }
.picks-sep { margin: 0 4px; color: var(--color-muted); }
.mono { font-family: var(--font-mono); }
.sub-text { font-size: var(--fs-xs); color: var(--color-muted); }
.win-yes { color: var(--color-accent, #e6a23c); font-weight: 600; }
.win-no { color: var(--color-muted); }
@media (max-width: 1100px) { .ledger-kpis { grid-template-columns: repeat(2, 1fr); } }
@media (max-width: 640px) { .ledger-kpis { grid-template-columns: 1fr; } }
</style>
