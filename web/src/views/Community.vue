<template>
  <div class="page-enter">
    <PageHeader title="社区策略实验室" :subtitle="`${lotteryStore.currentPositionName} · 社区选号信号对撞 / 胆拖结构优化 / 倍投与分奖审计`" />

    <!-- ① 社区策略对撞榜 -->
    <el-card v-loading="loading.community" style="margin-bottom: 16px">
      <template #header>
        <div class="card-header">
          <span>社区策略对撞榜 · 严格前向留样</span>
          <div class="toolbar">
            <span class="tool-label">期数</span>
            <el-input-number v-model="commRounds" :min="20" :max="150" :step="10" size="small" controls-position="right" />
            <span class="tool-label">每期注数</span>
            <el-input-number v-model="commPicks" :min="1" :max="16" size="small" controls-position="right" />
            <el-button size="small" type="primary" plain @click="loadCommunity">运行对撞</el-button>
          </div>
        </div>
      </template>

      <el-alert v-if="community" :title="community.conclusion" type="info" :closable="false" show-icon />
      <div v-if="community" class="hint">
        <b>怎么读</b>：所有信号策略共用同一副球位去重与分散覆盖逻辑，只在主球位权重上不同。「精确理论」由每期实际票组的结构感知 DP 算出，
        <b>Exact BH</b> 为泊松二项精确双侧检验的 BH-FDR 校正 p 值；&lt;0.05 才说明实测偏离了公平开奖理论。
        <b>McNemar BH</b> 是与理论均衡方案的逐期配对检验。常态 ROI 剔除浮动奖，必然为负。
      </div>

      <el-table v-if="community" :data="community.strategies" size="small" style="margin-top: 12px" max-height="460" :row-class-name="rowClass">
        <el-table-column prop="name" label="社区策略" min-width="170" />
        <el-table-column prop="family" label="流派" width="110" />
        <el-table-column label="实测期级" width="100" align="right">
          <template #default="{ row }"><b class="mono">{{ (row.round_win_rate * 100).toFixed(1) }}%</b></template>
        </el-table-column>
        <el-table-column label="精确理论" width="100" align="right">
          <template #default="{ row }"><span class="mono">{{ (row.exact_win_prob * 100).toFixed(1) }}%</span></template>
        </el-table-column>
        <el-table-column label="Wilson 95%" width="120" align="center">
          <template #default="{ row }"><span class="mono">{{ (row.wilson_ci[0] * 100).toFixed(1) }}–{{ (row.wilson_ci[1] * 100).toFixed(1) }}%</span></template>
        </el-table-column>
        <el-table-column label="结构增益" width="96" align="right">
          <template #default="{ row }"><span class="mono">+{{ (row.structure_gain * 100).toFixed(2) }}pp</span></template>
        </el-table-column>
        <el-table-column label="Exact BH" width="90" align="right">
          <template #default="{ row }"><span class="mono">{{ row.exact_bh.toFixed(3) }}</span></template>
        </el-table-column>
        <el-table-column label="McNemar BH" width="105" align="right">
          <template #default="{ row }"><span class="mono">{{ row.mcnemar_bh.toFixed(3) }}</span></template>
        </el-table-column>
        <el-table-column label="注级中奖" width="96" align="right">
          <template #default="{ row }"><span class="mono">{{ (row.ticket_win_rate * 100).toFixed(2) }}%</span></template>
        </el-table-column>
        <el-table-column label="常态 ROI" width="96" align="right">
          <template #default="{ row }"><span class="mono neg">{{ (row.normal_roi * 100).toFixed(1) }}%</span></template>
        </el-table-column>
      </el-table>

      <div v-if="community" class="leakage-bar">
        <div>
          <span class="leak-title">前视偏差演示</span>
          <span class="mono">诚实口径 {{ (community.leakage.honest_round_win_rate * 100).toFixed(1) }}% → 偷看答案 {{ (community.leakage.leaked_round_win_rate * 100).toFixed(0) }}%</span>
          <span class="leak-pp">虚增 +{{ community.leakage.inflation_pp.toFixed(1) }}pp</span>
        </div>
        <div class="hint-inline">{{ community.leakage.note }}</div>
      </div>
    </el-card>

    <!-- ② 胆拖结构精确优化器 -->
    <el-card v-loading="loading.dantuo" style="margin-bottom: 16px">
      <template #header>
        <div class="card-header">
          <span>胆拖结构精确优化器 · 同预算哪种结构更容易中奖</span>
          <div class="toolbar">
            <span class="tool-label">预算 ¥</span>
            <el-input-number v-model="dtBudget" :min="20" :max="20000" :step="100" size="small" controls-position="right" />
            <span class="tool-label">注数上限</span>
            <el-input-number v-model="dtMaxTickets" :min="20" :max="2000" :step="100" size="small" controls-position="right" />
            <el-button size="small" type="primary" plain @click="loadDantuo">枚举结构</el-button>
          </div>
        </div>
      </template>

      <el-alert v-if="dantuo" :title="dantuo.conclusion" type="info" :closable="false" show-icon />
      <div v-if="dantuo" class="hint">
        <b>池口径</b>：前区 {{ fmtPool(dantuo.front_pool) }} · 后区 {{ fmtPool(dantuo.back_pool) }}（留空自动取近 30 期高频号）。
        <b>号码对称性</b>：{{ dantuo.identity_test.identical ? '已验证：换任意具体胆码，精确中奖率与期望奖金逐位相同（追热/追冷等价）' : '未通过恒等校验' }}。
        <b>凯利 f*={{ dantuo.kelly.toFixed(1) }}</b>：数学上不建议下注。
      </div>

      <div v-if="dantuo" class="goal-grid">
        <div v-for="(label, key) in goalLabels" :key="key" class="goal-box">
          <div class="goal-title">{{ label }}</div>
          <template v-if="dantuo.optimal_by_goal[key]">
            <div class="goal-value mono">{{ (dantuo.optimal_by_goal[key].exact_round_win_prob * 100).toFixed(2) }}%</div>
            <div class="goal-sub mono">{{ dtStructText(dantuo.optimal_by_goal[key]) }} · {{ dantuo.optimal_by_goal[key].tickets }} 注 / ¥{{ dantuo.optimal_by_goal[key].cost }}</div>
          </template>
        </div>
      </div>

      <el-row v-if="dantuo" :gutter="16" style="margin-top: 12px">
        <el-col :xs="24" :md="14">
          <div class="sub-title">结构矩阵（按精确期级中奖率排序，显示前 40 项）</div>
          <el-table :data="dantuo.structures.slice(0, 40)" size="small" max-height="360">
            <el-table-column label="前胆+拖" width="86" align="center">
              <template #default="{ row }"><span class="mono">{{ row.front_dan }}+{{ row.front_tuo }}</span></template>
            </el-table-column>
            <el-table-column label="后胆+拖" width="86" align="center">
              <template #default="{ row }"><span class="mono">{{ row.back_dan }}+{{ row.back_tuo }}</span></template>
            </el-table-column>
            <el-table-column label="注数" width="76" align="right"><template #default="{ row }"><span class="mono">{{ row.tickets }}</span></template></el-table-column>
            <el-table-column label="成本" width="78" align="right"><template #default="{ row }"><span class="mono">¥{{ row.cost }}</span></template></el-table-column>
            <el-table-column label="精确期级" width="96" align="right">
              <template #default="{ row }"><b class="mono">{{ (row.exact_round_win_prob * 100).toFixed(2) }}%</b></template>
            </el-table-column>
            <el-table-column label="头奖概率" width="110" align="right">
              <template #default="{ row }"><span class="mono">1/{{ Math.round(1 / Math.max(row.jackpot_prob, 1e-12)).toLocaleString() }}</span></template>
            </el-table-column>
            <el-table-column label="期望净额" width="100" align="right">
              <template #default="{ row }"><span class="mono neg">¥{{ row.expected_net.toFixed(1) }}</span></template>
            </el-table-column>
          </el-table>
        </el-col>
        <el-col :xs="24" :md="10">
          <div class="sub-title">后区设胆代价（固定前区 0 胆）</div>
          <el-table :data="dantuo.dan_penalty" size="small" max-height="220">
            <el-table-column prop="back_dan" label="后胆" width="60" align="center" />
            <el-table-column prop="best_structure" label="最优结构" min-width="150" />
            <el-table-column label="精确期级" width="90" align="right">
              <template #default="{ row }"><span class="mono">{{ (row.exact_round_win_prob * 100).toFixed(2) }}%</span></template>
            </el-table-column>
            <el-table-column label="代价" width="82" align="right">
              <template #default="{ row }"><span class="mono neg">-{{ row.loss_pp.toFixed(2) }}pp</span></template>
            </el-table-column>
          </el-table>
          <div class="hint" style="margin-top: 8px">{{ dantuo.note }}</div>
        </el-col>
      </el-row>
    </el-card>

    <!-- ③ 倍投 / 追号与分奖稀释 -->
    <el-card v-loading="loading.betting">
      <template #header>
        <div class="card-header">
          <span>倍投 / 追号资金审计 · 分奖稀释</span>
          <div class="toolbar">
            <span class="tool-label">起步注数</span>
            <el-input-number v-model="btBase" :min="1" :max="10" size="small" controls-position="right" />
            <span class="tool-label">倍率</span>
            <el-input-number v-model="btMult" :min="1" :max="5" size="small" controls-position="right" />
            <span class="tool-label">最大步数</span>
            <el-input-number v-model="btSteps" :min="1" :max="12" size="small" controls-position="right" />
            <el-button size="small" type="primary" plain @click="loadBetting">审计资金曲线</el-button>
          </div>
        </div>
      </template>

      <el-alert v-if="betting" :title="betting.conclusion" type="warning" :closable="false" show-icon />
      <el-row v-if="betting" :gutter="16" style="margin-top: 12px">
        <el-col :xs="24" :md="14">
          <div class="sub-title">逐阶加码表（中奖即停，否则下一期加倍）</div>
          <el-table :data="betting.steps" size="small" max-height="320">
            <el-table-column prop="step" label="阶" width="52" align="center" />
            <el-table-column label="倍数" width="64" align="right"><template #default="{ row }"><span class="mono">×{{ row.multiplier }}</span></template></el-table-column>
            <el-table-column label="注数" width="68" align="right"><template #default="{ row }"><span class="mono">{{ row.tickets }}</span></template></el-table-column>
            <el-table-column label="本阶投入" width="92" align="right"><template #default="{ row }"><span class="mono">¥{{ row.cost }}</span></template></el-table-column>
            <el-table-column label="累计投入" width="96" align="right"><template #default="{ row }"><span class="mono">¥{{ row.cumulative_cost }}</span></template></el-table-column>
            <el-table-column label="到达概率" width="92" align="right"><template #default="{ row }"><span class="mono">{{ (row.prob_reach * 100).toFixed(1) }}%</span></template></el-table-column>
            <el-table-column label="本阶中奖率" width="100" align="right">
              <template #default="{ row }"><b class="mono">{{ (row.exact_win_prob * 100).toFixed(1) }}%</b></template>
            </el-table-column>
          </el-table>
        </el-col>
        <el-col :xs="24" :md="10">
          <div class="sub-title">资金曲线与风险</div>
          <div class="risk-grid">
            <div class="stat-box"><div class="stat-label">单轮最大投入</div><div class="stat-value mono">¥{{ betting.max_round_cost }}</div></div>
            <div class="stat-box"><div class="stat-label">连败触顶概率</div><div class="stat-value mono">{{ (betting.ruin_prob * 100).toFixed(2) }}%</div></div>
            <div class="stat-box"><div class="stat-label">单轮精确期望净额</div><div class="stat-value mono neg">¥{{ betting.round_expected_net.toFixed(2) }}</div></div>
            <div class="stat-box"><div class="stat-label">真实历史净值</div><div class="stat-value mono neg">¥{{ betting.historical.final_net.toFixed(1) }}</div></div>
            <div class="stat-box"><div class="stat-label">历史最大回撤</div><div class="stat-value mono">¥{{ betting.historical.max_drawdown.toFixed(1) }}</div></div>
            <div class="stat-box"><div class="stat-label">历史峰值单期投入</div><div class="stat-value mono">¥{{ betting.historical.peak_cost }}</div></div>
          </div>
          <div class="hint">
            仿真 {{ betting.simulation.paths }} 条路径净值分位：P05 ¥{{ betting.simulation.net_p05 }} / P50 ¥{{ betting.simulation.net_p50 }} / P95 ¥{{ betting.simulation.net_p95 }}。
            加码能把「至少中一次小奖」推到接近 100%，但每次中奖很可能只是 5 元末等奖，覆盖不了累计投入。
          </div>
          <div v-if="betting.dilution.applicable" class="dilution-box">
            <div class="sub-title">生日号分奖稀释（唯一与选号有关的真实决策）</div>
            <div class="mono">
              主球全 ≤31 组合占比 {{ (betting.dilution.all_birthday_combos_share * 100).toFixed(1) }}% ·
              实测 {{ (betting.dilution.observed_birthday_rate * 100).toFixed(1) }}% ·
              简化碰撞倍数 ×{{ betting.dilution.relative_collision_mult.toFixed(2) }}
            </div>
            <div class="hint">避开 ≤31 不会提高中奖概率；若中大奖，因避开人群聚集区而可能少分摊。仅此而已。</div>
          </div>
        </el-col>
      </el-row>
    </el-card>

    <!-- ④ 追号回本审计 -->
    <el-card v-loading="loading.chase" style="margin-bottom: 16px">
      <template #header>
        <div class="card-header">
          <span>追号回本审计 · 只追 N 级，回本要中多大的奖</span>
          <div class="toolbar">
            <span class="tool-label">每步注数</span>
            <el-input-number v-model="chTickets" :min="1" :max="20" size="small" controls-position="right" />
            <span class="tool-label">倍增</span>
            <el-input-number v-model="chMult" :min="1" :max="4" :step="0.5" size="small" controls-position="right" />
            <span class="tool-label">级数</span>
            <el-input-number v-model="chSteps" :min="1" :max="12" size="small" controls-position="right" />
            <el-button size="small" type="primary" plain @click="loadChase">审计回本</el-button>
          </div>
        </div>
      </template>

      <el-alert v-if="chase" :title="chase.conclusion" type="warning" :closable="false" show-icon />
      <template v-if="chase">
        <div class="hint">
          <b>怎么读</b>：追号 = 前期不中就加注，直到中奖或资金耗尽。每步的「回本等级」是能把前面累计投入全覆盖的最差奖级，
          rank 越小越难中（一等奖最前）。「到达概率」= 前面各级均未中奖的概率，「回收概率」= 该步中奖且奖金能回本的概率。
          <b>凯利 f*={{ chase.kelly.toFixed(1) }}</b>：负期望下数学上不该下注；追号只是把风险从「小奖少」换成「断崖面大」。
        </div>
        <el-table :data="chase.step_table" size="small" max-height="360" style="margin-top: 12px">
          <el-table-column prop="step" label="阶" width="52" align="center" />
          <el-table-column label="倍数" width="64" align="right"><template #default="{ row }"><span class="mono">×{{ row.multiplier.toFixed(1) }}</span></template></el-table-column>
          <el-table-column label="本阶投入" width="92" align="right"><template #default="{ row }"><span class="mono">¥{{ row.stake }}</span></template></el-table-column>
          <el-table-column label="累计投入" width="100" align="right"><template #default="{ row }"><span class="mono">¥{{ row.cumulative_cost }}</span></template></el-table-column>
          <el-table-column label="到达概率" width="96" align="right"><template #default="{ row }"><span class="mono">{{ (row.reach_prob * 100).toFixed(2) }}%</span></template></el-table-column>
          <el-table-column label="本阶中奖率" width="100" align="right"><template #default="{ row }"><span class="mono">{{ (row.hit_prob * 100).toFixed(2) }}%</span></template></el-table-column>
          <el-table-column label="回本所需奖级" min-width="150">
            <template #default="{ row }">
              <span class="mono">{{ row.breakeven_rank }} 等 {{ row.breakeven_name }}</span>
              <span class="neg"> ¥{{ row.breakeven_amount.toLocaleString() }}</span>
            </template>
          </el-table-column>
          <el-table-column label="回收概率" width="100" align="right">
            <template #default="{ row }"><b class="mono">{{ (row.recovery_prob * 100).toFixed(3) }}%</b></template>
          </el-table-column>
        </el-table>
        <div class="risk-grid" style="margin-top: 12px">
          <div class="stat-box"><div class="stat-label">追满总投入</div><div class="stat-value mono">¥{{ chase.total_cost }}</div></div>
          <div class="stat-box"><div class="stat-label">资金触顶概率</div><div class="stat-value mono neg">{{ (chase.ruin_prob * 100).toFixed(2) }}%</div></div>
          <div class="stat-box"><div class="stat-label">每轮期望净额</div><div class="stat-value mono neg">¥{{ chase.expected_net.toFixed(2) }}</div></div>
          <div class="stat-box"><div class="stat-label">凯利 f*</div><div class="stat-value mono">{{ chase.kelly.toFixed(1) }}</div></div>
        </div>
      </template>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { api, type BettingLabResult, type ChaseLabResult, type CommunityLabResult, type DantuoLabResult, type DantuoStructure } from '@/api'
import { useLotteryStore } from '@/stores/lottery'
import { useStrategyStore } from '@/stores/strategy'
import PageHeader from '@/components/PageHeader.vue'

const lotteryStore = useLotteryStore()
const strategyStore = useStrategyStore()
const code = computed(() => lotteryStore.currentCode)
const isSelection = computed(() => (lotteryStore.current?.balls?.[0]?.count ?? 6) > 1)

const commRounds = ref(60)
const commPicks = ref(5)
const dtBudget = ref(1680)
const dtMaxTickets = ref(840)
const btBase = ref(1)
const btMult = ref(2)
const btSteps = ref(6)
const chTickets = ref(1)
const chMult = ref(2)
const chSteps = ref(6)

const community = ref<CommunityLabResult | null>(null)
const dantuo = ref<DantuoLabResult | null>(null)
const betting = ref<BettingLabResult | null>(null)
const chase = ref<ChaseLabResult | null>(null)
const loading = reactive({ community: false, dantuo: false, betting: false, chase: false })

const goalLabels: Record<string, string> = {
  win: '同预算最高中奖率',
  big: '中奖率 + 头奖覆盖',
  jackpot: '最高头奖概率',
  value: '每元中奖率最优',
}

function fmtPool(p: number[]) {
  return p.map((v) => String(v).padStart(2, '0')).join(' ')
}
function dtStructText(s: DantuoStructure) {
  return `前${s.front_dan}胆+${s.front_tuo}拖 / 后${s.back_dan}胆+${s.back_tuo}拖`
}
function rowClass({ row }: { row: any }) {
  return row.id === 'theory' ? 'row-baseline' : ''
}

async function loadCommunity() {
  loading.community = true
  try {
    community.value = await api.communityLab({ lottery_code: code.value, rounds: commRounds.value, pick_count: commPicks.value })
  } finally {
    loading.community = false
  }
}
async function loadDantuo() {
  if (!isSelection.value) { dantuo.value = null; return }
  loading.dantuo = true
  try {
    dantuo.value = await api.dantuoLab({
      lottery_code: code.value, budget: dtBudget.value, max_tickets: dtMaxTickets.value,
    })
  } finally {
    loading.dantuo = false
  }
}
async function loadBetting() {
  loading.betting = true
  try {
    betting.value = await api.bettingLab({
      lottery_code: code.value, base_tickets: btBase.value, multiplier: btMult.value,
      max_steps: btSteps.value, rounds: 100,
    })
  } finally {
    loading.betting = false
  }
}
async function loadChase() {
  loading.chase = true
  try {
    chase.value = await api.chaseLab({
      lottery_code: code.value, tickets_per_step: chTickets.value,
      multiplier: chMult.value, steps: chSteps.value,
    })
  } finally {
    loading.chase = false
  }
}
function loadAll() {
  loadCommunity()
  loadDantuo()
  loadBetting()
  loadChase()
}

onMounted(() => {
  lotteryStore.load().then(() => loadAll())
})
watch(code, () => loadAll())
watch(() => strategyStore.configJSON, () => loadCommunity())
</script>

<style scoped>
.card-header { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; font-weight: 600; }
.toolbar { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.tool-label { font-size: var(--fs-sm); color: var(--color-muted); }
.hint { margin-top: 10px; font-size: var(--fs-sm); color: var(--color-muted); line-height: 1.7; }
.hint-inline { font-size: var(--fs-xs); color: var(--color-muted); line-height: 1.6; margin-top: 4px; }
.mono { font-family: var(--font-mono); font-variant-numeric: tabular-nums; }
.neg { color: var(--color-danger); }
.leakage-bar { margin-top: 12px; padding: 10px 12px; border: 1px solid var(--color-border); border-left: 3px solid var(--color-danger); background: var(--color-surface-2); }
.leak-title { font-weight: 600; margin-right: 10px; }
.leak-pp { margin-left: 10px; color: var(--color-danger); font-family: var(--font-mono); font-weight: 600; }
:deep(.row-baseline) { background: var(--color-accent-soft) !important; }
.goal-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(190px, 1fr)); gap: 10px; margin-top: 12px; }
.goal-box { padding: 10px 12px; border: 1px solid var(--color-border); background: var(--color-surface-2); }
.goal-title { font-size: var(--fs-xs); color: var(--color-muted); }
.goal-value { font-size: var(--fs-xl); font-weight: 600; color: var(--color-accent); margin-top: 2px; }
.goal-sub { font-size: var(--fs-xs); color: var(--color-muted); margin-top: 2px; }
.sub-title { font-size: var(--fs-md); font-weight: 600; margin-bottom: 8px; }
.risk-grid { display: grid; grid-template-columns: repeat(2, 1fr); gap: 8px; }
.dilution-box { margin-top: 12px; padding: 10px 12px; border: 1px solid var(--color-border); background: var(--color-surface-2); font-size: var(--fs-sm); }
</style>
